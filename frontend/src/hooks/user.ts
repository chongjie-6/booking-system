import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type User } from "@/lib/api";

// The signed-in user: null when signed out, undefined while loading. Fetched once, then changed only through setUser.
export function useUser() {
  const client = useQueryClient();
  const query = useQuery<User | null>({
    queryKey: ["/user"],
    queryFn: () => api.get<User>("/user"),
    staleTime: Infinity,
  });
  const user = query.isError ? null : query.data;
  return {
    user,
    isSignedOut: user === null,
    setUser: (u: User | null) => client.setQueryData(["/user"], u),
  };
}
