import { useLayoutEffect, useRef, type ComponentProps } from "react";
import type { Movie } from "@/lib/data";

const SNAP_MS = 700;

// Scrolls a looping list of films, rendered as two or more copies in a row: it drags, swipes, and eases to a card when
// let go. Spread track onto the list; snap(by) moves that many cards on.
export function useCarousel(movies: Movie[]) {
  const ref = useRef<HTMLUListElement>(null);
  const drag = useRef({ active: false, moved: false, x: 0, left: 0 });
  const anim = useRef({ running: false, raf: 0, from: 0, to: 0 });
  const idle = useRef(0);
  const touching = useRef(false);

  const offset = (i: number) =>
    (ref.current!.children[i] as HTMLElement).offsetLeft -
    (ref.current!.children[0] as HTMLElement).offsetLeft;

  const stopSnap = () => {
    clearTimeout(idle.current);
    cancelAnimationFrame(anim.current.raf);
    anim.current.running = false;
  };

  // Eases to the nearest card (or `by` cards on from it) over SNAP_MS, since CSS snapping has no duration control.
  const snap = (by = 0) => {
    stopSnap();
    const el = ref.current!;
    const a = anim.current;
    a.from = el.scrollLeft;
    a.to = offset(Math.round(a.from / offset(1)) + by);
    a.running = true;
    const ms = matchMedia("(prefers-reduced-motion: reduce)").matches
      ? 0
      : SNAP_MS;
    const start = performance.now();
    const frame = (now: number) => {
      const t = ms ? Math.min((now - start) / ms, 1) : 1;
      el.scrollLeft = a.from + (a.to - a.from) * (1 - (1 - t) ** 3);
      if (t < 1) a.raf = requestAnimationFrame(frame);
      else a.running = false;
    };
    a.raf = requestAnimationFrame(frame);
  };

  const snapWhenIdle = () => {
    clearTimeout(idle.current);
    idle.current = window.setTimeout(() => snap(), 150);
  };

  // Starts on the second copy, before the first paint, so there are films to either side.
  useLayoutEffect(() => {
    ref.current!.scrollTo({
      left: offset(movies.length),
      behavior: "instant",
    });
    return stopSnap;
  }, [movies]);

  // Keeps the scroll position inside the second copy, jumping by one copy's width.
  const wrap = () => {
    const el = ref.current!;
    const set = offset(movies.length);
    const shift =
      el.scrollLeft < set ? set : el.scrollLeft >= 2 * set ? -set : 0;
    if (!shift) return;
    el.scrollTo({ left: el.scrollLeft + shift, behavior: "instant" });
    drag.current.left += shift;
    anim.current.from += shift;
    anim.current.to += shift;
  };

  const endDrag = () => {
    const d = drag.current;
    if (!d.active) return;
    d.active = false;
    if (!d.moved) return;
    ref.current!.classList.remove("dragging");
    snap();
  };

  const track = {
    ref,
    onScroll: () => {
      wrap();
      if (!drag.current.active && !touching.current && !anim.current.running)
        snapWhenIdle();
    },
    onWheel: stopSnap,
    onTouchStart: () => {
      touching.current = true;
      stopSnap();
    },
    onTouchEnd: () => {
      touching.current = false;
      snapWhenIdle();
    },
    onDragStart: (e) => e.preventDefault(),
    onPointerDown: (e) => {
      stopSnap();
      if (e.pointerType !== "mouse" || e.button !== 0) return;
      drag.current = {
        active: true,
        moved: false,
        x: e.clientX,
        left: ref.current!.scrollLeft,
      };
    },
    onPointerMove: (e) => {
      const d = drag.current;
      const el = ref.current!;
      const dx = e.clientX - d.x;
      if (!d.active || (!d.moved && Math.abs(dx) < 5)) return;
      if (!d.moved) {
        d.moved = true;
        el.setPointerCapture(e.pointerId);
        el.classList.add("dragging");
      }
      el.scrollLeft = d.left - dx;
    },
    onPointerUp: endDrag,
    onPointerCancel: endDrag,
    onClickCapture: (e) => {
      if (drag.current.moved) e.preventDefault();
    },
  } satisfies ComponentProps<"ul">;

  return { track, snap };
}
