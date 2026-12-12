import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, type User } from "@/lib/api";

// The signed-in user: null when signed out, undefined while loading. Fetched once, then changed only through setUser.
export function useUser() {
  const client = useQueryClient();
  const { isLoading, isError, error, data, refetch } = useQuery<User | null>({
    queryKey: ["/user"],
    queryFn: () => api.get<User>("/user"),
    staleTime: Infinity,
    // The sign-in form calls this hook but only shows once the fetch has failed, so refetching on mount would loop.
    retryOnMount: false,
  });

  const user = isError ? null : data;
  return {
    user,
    isSignedOut: user === null,
    isLoading,
    isError: isError && !(error instanceof ApiError && error.status === 401),
    refetch,
    setUser: (u: User | null) => client.setQueryData(["/user"], u),
  };
}
