import { useCallback, useEffect, useEffectEvent, useRef, useState } from "react";

const AUTO_MS = 30_000;

// Whether the element given ref has scrolled up behind the masthead.
export function useScrolledPast() {
  const [past, setPast] = useState(false);
  const ref = useCallback((el: HTMLElement) => {
    const masthead = document.querySelector(".masthead")?.clientHeight ?? 0;
    const io = new IntersectionObserver(([e]) => setPast(!e.isIntersecting), {
      rootMargin: `-${masthead}px 0px 0px`,
    });
    io.observe(el);
    return () => io.disconnect();
  }, []);

  return [ref, past] as const;
}

// Calls turn once waiting has stayed true for AUTO_MS. Going false then true starts the wait again.
export function useAutoTurn(waiting: boolean, turn: () => void) {
  const onDue = useEffectEvent(turn);

  useEffect(() => {
    if (!waiting) return;
    const t = setTimeout(() => onDue(), AUTO_MS);
    return () => clearTimeout(t);
  }, [waiting]);
}

// The key of the trailer that YouTube says is playing in the iframe given ref, read from its data-key.
export function usePlayingTrailer() {
  const ref = useRef<HTMLIFrameElement>(null);
  const [playing, setPlaying] = useState<string>();

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      const v = ref.current;
      if (!v || e.source !== v.contentWindow || typeof e.data !== "string") return;
      if (JSON.parse(e.data).info?.playerState === 1) setPlaying(v.dataset.key);
    };
    addEventListener("message", onMessage);
    return () => removeEventListener("message", onMessage);
  }, []);

  return [ref, playing] as const;
}
