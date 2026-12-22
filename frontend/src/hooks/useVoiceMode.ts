import { useCallback, useEffect, useRef, useState } from "react";

interface SpeechRecognitionEventLike extends Event {
  resultIndex: number;
  results: {
    length: number;
    [index: number]: {
      isFinal: boolean;
      [altIndex: number]: { transcript: string };
    };
  };
}

interface SpeechRecognitionErrorEventLike extends Event {
  error: string;
}

interface SpeechRecognitionLike extends EventTarget {
  continuous: boolean;
  interimResults: boolean;
  lang: string;
  onresult: ((event: SpeechRecognitionEventLike) => void) | null;
  onerror: ((event: SpeechRecognitionErrorEventLike) => void) | null;
  onend: (() => void) | null;
  start(): void;
  stop(): void;
}

type SpeechRecognitionCtor = new () => SpeechRecognitionLike;

function getSpeechRecognitionCtor(): SpeechRecognitionCtor | null {
  const w = window as unknown as {
    SpeechRecognition?: SpeechRecognitionCtor;
    webkitSpeechRecognition?: SpeechRecognitionCtor;
  };
  return w.SpeechRecognition ?? w.webkitSpeechRecognition ?? null;
}

function stripMarkdownForSpeech(raw: string): string {
  let s = raw
    // Avoid reading long fenced code blocks character-by-character.
    .replace(/```[\s\S]*?```/g, " Code snippet is ready in the workspace. ")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/!\[([^\]]*)\]\([^)]+\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
    .replace(/^\s{0,3}#{1,6}\s+/gm, "")
    .replace(/^\s*[-*+]\s+/gm, "")
    .replace(/[*_~>|]/g, " ")
    .replace(/https?:\/\/\S+/g, "")
    .replace(/\s+/g, " ")
    .trim();
  if (s.length > 900) {
    s = s.slice(0, 900).replace(/\s+\S*$/, "") + ".";
  }
  return s;
}

function splitSpeechChunks(text: string, maxLen = 200): string[] {
  const sentences = text.split(/(?<=[.!?])\s+/);
  const chunks: string[] = [];
  let current = "";
  for (const sent of sentences) {
    const clean = sent.trim();
    if (!clean) continue;
    if ((current + " " + clean).trim().length <= maxLen) {
      current = (current + " " + clean).trim();
    } else {
      if (current) chunks.push(current);
      current = clean;
    }
  }
  if (current) chunks.push(current);
  return chunks.length > 0 ? chunks : [text];
}

interface UseVoiceModeOptions {
  paused: boolean;
  onInterimTranscript: (text: string) => void;
  onFinalTranscript: (text: string) => void;
  onError: (message: string) => void;
}

export function useVoiceMode({
  paused,
  onInterimTranscript,
  onFinalTranscript,
  onError,
}: UseVoiceModeOptions) {
  const [active, setActive] = useState(false);
  const [speakReplies, setSpeakReplies] = useState(true);
  const [isSpeaking, setIsSpeaking] = useState(false);
  const [lastSpokenText, setLastSpokenText] = useState("");
  const [supported] = useState(() => getSpeechRecognitionCtor() !== null);
  const [ttsSupported] = useState(
    () => typeof window !== "undefined" && "speechSynthesis" in window,
  );

  const recognitionRef = useRef<SpeechRecognitionLike | null>(null);
  const activeRef = useRef(active);
  const pausedRef = useRef(paused);
  const speakingRef = useRef(isSpeaking);
  const speakRepliesRef = useRef(speakReplies);
  const speakTokenRef = useRef(0);
  const callbacksRef = useRef({ onInterimTranscript, onFinalTranscript, onError });

  activeRef.current = active;
  speakingRef.current = isSpeaking;
  pausedRef.current = paused || isSpeaking;
  speakRepliesRef.current = speakReplies;
  callbacksRef.current = { onInterimTranscript, onFinalTranscript, onError };

  const stopSpeaking = useCallback(() => {
    speakTokenRef.current += 1;
    setIsSpeaking(false);
    if (typeof window !== "undefined" && "speechSynthesis" in window) {
      window.speechSynthesis.cancel();
    }
  }, []);

  const stopRecognition = useCallback(() => {
    if (recognitionRef.current) {
      try {
        recognitionRef.current.onend = null;
        recognitionRef.current.stop();
      } catch {
        // ignore already stopped
      }
      recognitionRef.current = null;
    }
  }, []);

  const startRecognition = useCallback(() => {
    const Ctor = getSpeechRecognitionCtor();
    if (!Ctor) {
      callbacksRef.current.onError(
        "Voice input is not supported in this browser (requires Web Speech API).",
      );
      setActive(false);
      return;
    }

    stopRecognition();
    const rec = new Ctor();
    rec.continuous = true;
    rec.interimResults = true;
    rec.lang = "en-US";

    rec.onresult = (event) => {
      if (pausedRef.current) return;
      let interim = "";
      let finalChunk = "";
      for (let i = event.resultIndex; i < event.results.length; i++) {
        const res = event.results[i];
        const text = res[0]?.transcript ?? "";
        if (res.isFinal) {
          finalChunk += text + " ";
        } else {
          interim += text;
        }
      }
      if (interim.trim()) {
        callbacksRef.current.onInterimTranscript(interim.trim());
      }
      if (finalChunk.trim()) {
        callbacksRef.current.onFinalTranscript(finalChunk.trim());
      }
    };

    rec.onerror = (event) => {
      if (event.error === "aborted" || event.error === "no-speech") return;
      if (event.error === "not-allowed" || event.error === "service-not-allowed") {
        callbacksRef.current.onError(
          "Microphone permission denied. Allow microphone access to use Voice Mode.",
        );
        setActive(false);
      } else {
        callbacksRef.current.onError(`Voice recognition error: ${event.error}`);
      }
    };

    rec.onend = () => {
      // Keep listening continuously while Voice Mode remains active and unpaused.
      if (activeRef.current && !pausedRef.current) {
        try {
          rec.start();
        } catch {
          // ignore restart race
        }
      }
    };

    recognitionRef.current = rec;
    try {
      rec.start();
    } catch {
      // ignore duplicate start
    }
  }, [stopRecognition]);

  useEffect(() => {
    if (!active) {
      stopRecognition();
      return;
    }
    if (paused || isSpeaking) {
      stopRecognition();
      return;
    }
    startRecognition();
    return () => stopRecognition();
  }, [active, paused, isSpeaking, startRecognition, stopRecognition]);

  useEffect(() => {
    return () => {
      stopRecognition();
      if (typeof window !== "undefined" && "speechSynthesis" in window) {
        window.speechSynthesis.cancel();
      }
    };
  }, [stopRecognition]);

  const toggle = useCallback(() => {
    if (!supported) {
      callbacksRef.current.onError(
        "Voice input is not supported in this browser (use Chrome or Edge).",
      );
      return;
    }
    if (speakingRef.current) {
      stopSpeaking();
    }
    setActive((v) => !v);
  }, [supported, stopSpeaking]);

  const speak = useCallback((rawText: string) => {
    const clean = stripMarkdownForSpeech(rawText);
    if (!clean) return;
    setLastSpokenText(clean);
    if (!speakRepliesRef.current) return;
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;

    const token = ++speakTokenRef.current;
    window.speechSynthesis.cancel();
    const chunks = splitSpeechChunks(clean);

    const speakChunk = (idx: number) => {
      if (speakTokenRef.current !== token || idx >= chunks.length) {
        if (speakTokenRef.current === token) {
          setIsSpeaking(false);
        }
        return;
      }
      const utter = new SpeechSynthesisUtterance(chunks[idx]);
      utter.rate = 1.04;
      utter.onstart = () => {
        if (speakTokenRef.current === token) {
          setIsSpeaking(true);
        }
      };
      utter.onend = () => {
        if (speakTokenRef.current !== token) return;
        speakChunk(idx + 1);
      };
      utter.onerror = () => {
        if (speakTokenRef.current === token) {
          setIsSpeaking(false);
        }
      };
      setIsSpeaking(true);
      window.speechSynthesis.speak(utter);
    };

    speakChunk(0);
  }, []);

  return {
    active,
    supported,
    ttsSupported,
    speakReplies,
    setSpeakReplies,
    isSpeaking,
    lastSpokenText,
    toggle,
    speak,
    stopSpeaking,
  };
}
