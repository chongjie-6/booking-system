import { Link } from "react-router";
import { formatDay, formatRuntime, slug, type Movie } from "@/lib/data";
import { Poster } from "@/components/Poster";
import { useCarousel } from "@/hooks/carousel";

// soon: the films are coming soon, so each shows its opening day and has an h3 to sit under the section's h2.
export function Carousel({
  movies,
  soon = false,
}: {
  movies: Movie[];
  soon?: boolean;
}) {
  const Heading = soon ? "h3" : "h2";
  const { track, snap } = useCarousel(movies);
  // Enough copies that a 4K-wide window (~17 cards) never runs past the last one.
  const copies = 2 + Math.ceil(17 / movies.length);

  return (
    <>
      <ul {...track} className="carousel">
        {Array.from({ length: copies }, (_, copy) =>
          movies.map((movie) => (
            <li key={`${copy}-${movie.movieID}`} aria-hidden={copy !== 1}>
              <Link
                to={`/movies/${slug(movie.title)}`}
                tabIndex={-1}
                aria-hidden="true"
              >
                <Poster movie={movie} />
              </Link>
              <Heading>
                <Link
                  to={`/movies/${slug(movie.title)}`}
                  tabIndex={copy === 1 ? undefined : -1}
                >
                  {movie.title}
                </Link>
              </Heading>
              <p className="meta">
                <span className="rating">{movie.rating}</span>
                <span>{formatRuntime(movie.runtimeMinutes)}</span>
                {soon && (
                  <span>
                    From {formatDay(new Date(movie.showings[0].startsAt), movie.showings[0].timeZone)}
                  </span>
                )}
              </p>
            </li>
          )),
        )}
      </ul>
      {/* For anyone who can't drag or swipe. */}
      <div className="carousel-nav">
        <button aria-label="Previous film" onClick={() => snap(-1)}>
          ‹
        </button>
        <button aria-label="Next film" onClick={() => snap(1)}>
          ›
        </button>
      </div>
    </>
  );
}
