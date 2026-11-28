import JoinRoomForm from '@/components/JoinRoomForm'

export default function Home() {
  return (
    <JoinRoomForm
      title="Join a Q&A Room"
      description="Enter a room name to join or create a new Q&A session."
      autoFocus
      sx={{ maxWidth: 600, mx: 'auto', mt: 4 }}
    />
  )
}
