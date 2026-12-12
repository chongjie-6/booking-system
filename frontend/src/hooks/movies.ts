import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Movie } from "@/lib/data";

// The listings every page shares through the query cache, fetched once per visit: they don't go stale on their own, and
// admin edits invalidate them.
export function useMovies() {
  const { isPending, error, data, refetch } = useQuery({
    queryKey: ["/movies"],
    queryFn: () => api.get<Movie[]>("/movies"),
    staleTime: Infinity,
  });

  return {
    movies: data,
    retry: () => refetch(),
    isLoading: isPending,
    isError: !!error,
  };
}

// Only the coming-soon page says when these couldn't load. Beside other films they're nice to have, so a failure just
// leaves them out.
export function useComingSoonMovies() {
  const { isPending, error, data, refetch } = useQuery({
    queryKey: ["/movies/coming-soon"],
    queryFn: () => api.get<Movie[]>("/movies/coming-soon"),
    staleTime: Infinity,
  });

  return {
    movies: data,
    retry: () => refetch(),
    isLoading: isPending,
    isError: !!error,
  };
}
