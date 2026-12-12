import { useComingSoonMovies } from "@/hooks/movies";
import { FilmList } from "@/components/FilmList";
import { MoviesStatus } from "@/components/MoviesStatus";
import { TmdbCredit } from "@/components/Poster";
import { useTitle } from "@/hooks/title";

export default function ComingSoon() {
  const { movies, retry: onRetry, isLoading, isError } = useComingSoonMovies();
  useTitle("Coming soon");

  return (
    <>
      <main>
        <h1 tabIndex={-1}>Coming soon</h1>
        <MoviesStatus movies={movies} isLoading={isLoading} isError={isError} onRetry={onRetry} />
        {movies?.length === 0 && (
          <p className="none">No upcoming films have been announced yet.</p>
        )}
        {movies && <FilmList movies={movies} soon />}
      </main>
      {movies?.some((m) => m.posterPath) && <TmdbCredit />}
    </>
  );
}
