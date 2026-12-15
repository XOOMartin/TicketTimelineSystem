import * as api from 'lib/api'
import useAuth from 'hooks/useAuth'
import useResource from 'hooks/useResource'
import useWeek from 'hooks/useWeek'

// One member's dashboard, for admins. id is undefined until the router is
// ready.
export default function useMemberWeek(id: string | undefined) {
  const [week, setWeek] = useWeek()
  const { user } = useAuth()
  // Kept per viewer, member and week, so going back to a member shows them at once
  const { data, isLoading, error } = useResource(
    id ? () => api.fetchMemberWeek(id, week) : null,
    [id, week],
    user && id ? `member-week:${user.id}:${id}:${week}` : null,
  )

  return { week, setWeek, data, isLoading, error }
}
