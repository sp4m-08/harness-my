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
  const [speakReplies, setSpeakReplies] = useState(false);
  const [supported] = useState(() => getSpeechRecognitionCtor() !== null);

  const recognitionRef = useRef<SpeechRecognitionLike | null>(null);
  const activeRef = useRef(active);
  const pausedRef = useRef(paused);
  const speakRepliesRef = useRef(speakReplies);
  const callbacksRef = useRef({ onInterimTranscript, onFinalTranscript, onError });

  activeRef.current = active;
  pausedRef.current = paused;
  speakRepliesRef.current = speakReplies;
  callbacksRef.current = { onInterimTranscript, onFinalTranscript, onError };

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
        "Voice mode is not supported in this browser (requires Web Speech API).",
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
      // Keep listening continuously while Voice Mode remains active.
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
      if ("speechSynthesis" in window) {
        window.speechSynthesis.cancel();
      }
      return;
    }
    if (paused) {
      stopRecognition();
      return;
    }
    startRecognition();
    return () => stopRecognition();
  }, [active, paused, startRecognition, stopRecognition]);

  const toggle = useCallback(() => {
    if (!supported) {
      callbacksRef.current.onError(
        "Voice mode is not supported in this browser (use Chrome or Edge).",
      );
      return;
    }
    setActive((v) => !v);
  }, [supported]);

  const speak = useCallback((text: string) => {
    if (!activeRef.current || !speakRepliesRef.current || !text.trim()) return;
    if (!("speechSynthesis" in window)) return;
    window.speechSynthesis.cancel();
    const utter = new SpeechSynthesisUtterance(text);
    utter.rate = 1.05;
    window.speechSynthesis.speak(utter);
  }, []);

  return {
    active,
    supported,
    speakReplies,
    setSpeakReplies,
    toggle,
    speak,
  };
}
