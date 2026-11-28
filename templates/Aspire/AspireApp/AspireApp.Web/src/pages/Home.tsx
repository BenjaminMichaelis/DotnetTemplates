import Container from '@mui/material/Container'
import JoinRoomForm from '@/components/JoinRoomForm'

export default function Home() {
  return (
    <Container maxWidth="sm" disableGutters sx={{ mt: 4 }}>
      <JoinRoomForm
        title="Join a Q&A Room"
        description="Enter a room name to join or create a new Q&A session."
        autoFocus
      />
    </Container>
  )
}
