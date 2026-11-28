import { useState, useEffect } from 'react'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Card from '@mui/material/Card'
import CardContent from '@mui/material/CardContent'
import CardActions from '@mui/material/CardActions'
import Typography from '@mui/material/Typography'
import Grid from '@mui/material/Grid'
import Dialog from '@mui/material/Dialog'
import DialogTitle from '@mui/material/DialogTitle'
import DialogContent from '@mui/material/DialogContent'
import DialogActions from '@mui/material/DialogActions'
import TextField from '@mui/material/TextField'
import CircularProgress from '@mui/material/CircularProgress'
import Container from '@mui/material/Container'
import Stack from '@mui/material/Stack'
import AddIcon from '@mui/icons-material/Add'
import DeleteIcon from '@mui/icons-material/Delete'
import EditIcon from '@mui/icons-material/Edit'
import { useSnackbar } from 'notistack'
import { RoomDto } from '@/types'
import { apiClient } from '@/services/apiClient'
import JoinRoomForm from '@/components/JoinRoomForm'

export default function MyRooms() {
  const [rooms, setRooms] = useState<RoomDto[]>([])
  const [loading, setLoading] = useState(true)
  const [createDialogOpen, setCreateDialogOpen] = useState(false)
  const [newRoomName, setNewRoomName] = useState('')
  const { enqueueSnackbar } = useSnackbar()

  useEffect(() => {
    // State is only set from the async callbacks, never synchronously in the effect body.
    let cancelled = false
    apiClient
      .get<RoomDto[]>('/api/rooms/my')
      .then((data) => {
        if (!cancelled) setRooms(data)
      })
      .catch(() => {
        if (!cancelled) enqueueSnackbar('Failed to load rooms', { variant: 'error' })
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [enqueueSnackbar])

  const handleCreateRoom = async () => {
    if (!newRoomName.trim()) {
      enqueueSnackbar('Room name is required', { variant: 'error' })
      return
    }

    try {
      const room = await apiClient.post<RoomDto>('/api/rooms', { friendlyName: newRoomName })
      setRooms([...rooms, room])
      setCreateDialogOpen(false)
      setNewRoomName('')
      enqueueSnackbar('Room created successfully', { variant: 'success' })
    } catch (error) {
      enqueueSnackbar(error instanceof Error ? error.message : 'Failed to create room', { variant: 'error' })
    }
  }

  const handleDeleteRoom = async (roomId: string) => {
    if (!confirm('Are you sure you want to delete this room?')) {
      return
    }

    try {
      await apiClient.delete(`/api/rooms/${roomId}`)
      setRooms(rooms.filter((r) => r.id !== roomId))
      enqueueSnackbar('Room deleted successfully', { variant: 'success' })
    } catch {
      enqueueSnackbar('Failed to delete room', { variant: 'error' })
    }
  }

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', mt: 4 }}>
        <CircularProgress aria-label="Loading" />
      </Box>
    )
  }

  return (
    <Box>
      <Stack
        direction={{ xs: 'column', sm: 'row' }}
        spacing={2}
        sx={{ justifyContent: 'space-between', alignItems: { xs: 'stretch', sm: 'center' }, mb: 3 }}
      >
        <Typography variant="h4" component="h1">
          My Rooms
        </Typography>
        <Button
          variant="contained"
          startIcon={<AddIcon />}
          onClick={() => setCreateDialogOpen(true)}
          data-testid="create-room-button"
        >
          Create Room
        </Button>
      </Stack>

      {rooms.length === 0 ? (
        <Typography variant="body1" color="text.secondary">
          You haven't created any rooms yet.
        </Typography>
      ) : (
        <Grid container spacing={3}>
          {rooms.map((room) => (
            <Grid size={{ xs: 12, sm: 6, md: 4 }} key={room.id}>
              <Card>
                <CardContent>
                  <Typography variant="h6" component="h2" gutterBottom>
                    {room.friendlyName}
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    Room ID: {room.id.substring(0, 8)}...
                  </Typography>
                </CardContent>
                <CardActions>
                  <Button
                    size="small"
                    startIcon={<EditIcon />}
                    href={`/room/${room.friendlyName}/manage`}
                  >
                    Manage
                  </Button>
                  <Button
                    size="small"
                    color="error"
                    startIcon={<DeleteIcon />}
                    onClick={() => handleDeleteRoom(room.id)}
                  >
                    Delete
                  </Button>
                </CardActions>
              </Card>
            </Grid>
          ))}
        </Grid>
      )}

      <Container maxWidth="sm" disableGutters sx={{ mt: 6 }}>
        <JoinRoomForm
          title="Join an Existing Room"
          description="Enter a room name to join a Q&A session."
          titleComponent="h2"
        />
      </Container>

      <Dialog open={createDialogOpen} onClose={() => setCreateDialogOpen(false)}>
        <DialogTitle>Create New Room</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            margin="dense"
            label="Room Name"
            fullWidth
            value={newRoomName}
            onChange={(e) => setNewRoomName(e.target.value)}
            placeholder="my-awesome-room"
            slotProps={{ htmlInput: { 'data-testid': 'room-name-dialog-input' } }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateDialogOpen(false)}>Cancel</Button>
          <Button onClick={handleCreateRoom} variant="contained" data-testid="create-room-dialog-button">
            Create
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
