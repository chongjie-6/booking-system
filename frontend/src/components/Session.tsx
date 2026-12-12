import type { ReactNode } from "react";
import { Link, useParams } from "react-router";
import { useMovies, useSoon } from "@/hooks/movies";
import { useTitle } from "@/hooks/title";
import { findShowtime, type Showtime } from "@/lib/data";
import { MoviesStatus } from "@/components/MoviesStatus";

// Finds the session named in the URL, or says why it can't.
export function Session({
  title,
  children,
}: {
  title: string;
  children: (showtime: Showtime) => ReactNode;
}) {
  const { eventID = "" } = useParams();
  const { movies: showing, retry: onRetry } = useMovies();
  const soon = useSoon();
  // Every film with a showing, so a coming-soon film's sessions can be booked too.
  const movies = showing && soon && { ...showing, ...soon };
  const showtime = movies && findShowtime(movies, eventID);
  useTitle(title);
  if (showtime) return children(showtime);
  return (
    <main>
      <h1 tabIndex={-1}>{title}</h1>
      <MoviesStatus movies={movies} onRetry={onRetry} />
      {movies && (
        <p className="none">
          This session isn't on any more.{" "}
          <Link className="link" to="/">
            See what's showing
          </Link>
        </p>
      )}
    </main>
  );
}
