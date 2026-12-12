import type { Movie } from "@/lib/data";

// Films already loaded stay up when a later refetch fails, so the error only shows without them.
export function MoviesStatus({
  movies,
  isLoading,
  isError,
  onRetry,
}: {
  movies: Movie[] | undefined;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
}) {
  if (isLoading)
    return (
      <p className="none" role="status">
        Loading films…
      </p>
    );
  if (isError && !movies)
    return (
      <p className="error" role="alert">
        Couldn't load the films.{" "}
        <button className="link" onClick={onRetry}>
          Try again
        </button>
      </p>
    );
  return null;
}
