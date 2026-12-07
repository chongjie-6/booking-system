import { useQuery } from '@tanstack/react-query'
import { api, loaded } from '@/lib/api'
import type { Movie } from '@/lib/data'

// The listings every page shares through the query cache, fetched once per visit: they don't go stale on their own, and
// admin edits invalidate them.
export function useMovies() {
  const query = useQuery({ queryKey: ['/movies'], queryFn: () => api.get<Movie[]>('/movies'), staleTime: Infinity })
  return { movies: loaded(query), retry: () => query.refetch() }
}

// Coming soon is nice to have, so a failure just leaves it empty.
export function useSoon() {
  const query = useQuery({ queryKey: ['/movies/coming-soon'], queryFn: () => api.get<Movie[]>('/movies/coming-soon'), staleTime: Infinity })
  return query.isError ? [] : query.data
}
