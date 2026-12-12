import { Link } from "react-router";
import { formatDay, formatRuntime, slug, type Movie } from "@/lib/data";
import { Poster } from "@/components/Poster";

// soon: the films are coming soon, so each shows its opening day.
export function FilmList({
  movies,
  soon = false,
}: {
  movies: Movie[];
  soon?: boolean;
}) {
  return (
    <ul className="listing">
      {movies.map((movie) => (
        <li key={movie.movieID} className="film">
          <Link
            to={`/movies/${slug(movie.title)}`}
            tabIndex={-1}
            aria-hidden="true"
          >
            <Poster movie={movie} />
          </Link>
          <div>
            <h2>
              <Link to={`/movies/${slug(movie.title)}`}>{movie.title}</Link>
            </h2>
            <p className="meta">
              <span>{movie.genre}</span>
              <span>{formatRuntime(movie.runtimeMinutes)}</span>
              <span className="rating">{movie.rating}</span>
              {soon && (
                <span>
                  From{" "}
                  {formatDay(
                    new Date(movie.showings[0].startsAt),
                    movie.showings[0].timeZone,
                  )}
                </span>
              )}
            </p>
            <p className="synopsis">{movie.synopsis}</p>
          </div>
        </li>
      ))}
    </ul>
  );
}
