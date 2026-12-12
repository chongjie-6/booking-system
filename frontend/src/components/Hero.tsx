import { useRef, useState } from "react";
import { Link } from "react-router";
import { useAutoTurn, usePlayingTrailer, useScrolledPast } from "@/hooks/hero";
import { backdropURL, slug, type Movie } from "@/lib/data";

const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)").matches;
// How far a swipe has to travel before it turns the slide, rather than springing back.
const SWIPE_PX = 50;

// Full-width banner for the featured films: a muted trailer playing behind the text, else the backdrop.
// With several films it swipes like the carousel, looping past either end.
export function Hero({ movies }: { movies: Movie[] }) {
  const [i, setI] = useState(0);
  // Once the banner has scrolled up behind the masthead, the masthead turns solid.
  const [ref, past] = useScrolledPast();
  // How far the slides are being dragged, and the slide (-1, 0 or 1) they ease to once let go.
  const [dx, setDx] = useState(0);
  const [settle, setSettle] = useState<number | null>(null);
  // The film a dot was pressed for: it stands in as the slide being eased to.
  const [jump, setJump] = useState<number | null>(null);
  const drag = useRef({ active: false, moved: false, x: 0 });
  // The player stays hidden until its trailer is playing, so a browser that can't play it (or blocks autoplay) keeps
  // the backdrop instead of a black box.
  const [video, playing] = usePlayingTrailer();
  const n = movies.length;
  const loop = n > 1;
  const at = (k: number) =>
    jump !== null && k === settle ? movies[jump] : movies[(((i + k) % n) + n) % n];
  // The film being shown or eased to, so the dots move as soon as the slide does.
  const to = settle === null ? i : jump ?? (((i + settle) % n) + n) % n;

  // Moves on to the next film by itself; any swipe or dot press restarts the wait.
  useAutoTurn(loop && !reducedMotion && settle === null && !dx, () => setSettle(1));

  if (!n) return null;

  const finish = (dir: number) => {
    setI((j) => jump ?? (((j + dir) % n) + n) % n);
    setJump(null);
    setDx(0);
    setSettle(null);
  };

  const release = () => {
    const d = drag.current;
    if (!d.active) return;
    d.active = false;
    if (!d.moved) return;
    const dir = dx < -SWIPE_PX ? 1 : dx > SWIPE_PX ? -1 : 0;
    // No transition runs (so no transitionend) when nothing would move.
    if (reducedMotion || (!dir && !dx)) finish(dir);
    else setSettle(dir);
  };

  return (
    <section
      ref={ref}
      className="hero"
      aria-label="Featured"
      aria-roledescription="carousel"
      data-past={past || undefined}
    >
      <div
        className={settle === null ? "hero-track" : "hero-track settling"}
        style={
          loop
            ? {
                translate:
                  settle === null
                    ? `calc(-100% + ${dx}px)`
                    : `${-100 - 100 * settle}%`,
              }
            : undefined
        }
        onTransitionEnd={(e) => {
          if (e.target === e.currentTarget && settle !== null) finish(settle);
        }}
        onDragStart={(e) => e.preventDefault()}
        onPointerDown={(e) => {
          if (!loop || settle !== null || e.button !== 0) return;
          drag.current = { active: true, moved: false, x: e.clientX };
        }}
        onPointerMove={(e) => {
          const d = drag.current;
          const move = e.clientX - d.x;
          if (!d.active || (!d.moved && Math.abs(move) < 5)) return;
          if (!d.moved) {
            d.moved = true;
            e.currentTarget.setPointerCapture(e.pointerId);
          }
          setDx(move);
        }}
        onPointerUp={release}
        onPointerCancel={release}
        onClickCapture={(e) => {
          if (drag.current.moved) e.preventDefault();
        }}
      >
        {(loop ? [-1, 0, 1] : [0]).map((k) => {
          const movie = at(k);
          const trailer = k === 0 && movie.trailerKey && !reducedMotion;
          return (
            <div key={k} className="hero-slide" inert={k !== 0}>
              {movie.backdropPath && (
                <img
                  className="hero-media"
                  src={backdropURL(movie.backdropPath)}
                  alt=""
                />
              )}
              {trailer && (
                <iframe
                  key={movie.trailerKey}
                  ref={video}
                  data-key={movie.trailerKey}
                  data-playing={playing === movie.trailerKey || undefined}
                  className="hero-media hero-video"
                  src={`https://www.youtube-nocookie.com/embed/${movie.trailerKey}?autoplay=1&mute=1&loop=1&playlist=${movie.trailerKey}&controls=0&disablekb=1&playsinline=1&rel=0&enablejsapi=1&origin=${location.origin}`}
                  // Asks the player to post its state, which is how it says it's playing.
                  onLoad={(e) =>
                    e.currentTarget.contentWindow?.postMessage(
                      JSON.stringify({ event: "listening", id: 1, channel: "widget" }),
                      "https://www.youtube-nocookie.com",
                    )
                  }
                  title={`${movie.title} trailer`}
                  allow="autoplay; encrypted-media"
                  tabIndex={-1}
                  aria-hidden="true"
                />
              )}
              <div className="hero-body">
                <p className="hero-tag">Featured</p>
                <h2>{movie.title}</h2>
                <p className="hero-synopsis">{movie.synopsis}</p>
                <Link className="primary" to={`/movies/${slug(movie.title)}`}>
                  Book now
                </Link>
              </div>
            </div>
          );
        })}
      </div>
      {loop && (
        <div className="hero-body hero-nav">
          <div className="hero-dots">
            {movies.map((m, j) => (
              <button
                key={m.movieID}
                aria-label={`Show ${m.title}`}
                aria-pressed={j === to}
                onClick={() => {
                  if (settle !== null || j === i) return;
                  if (reducedMotion) return setI(j);
                  setJump(j);
                  setSettle(j > i ? 1 : -1);
                }}
              />
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
