import { useState, type ElementType } from 'react'
import { useNavigate } from 'react-router-dom'
import Box from '@mui/material/Box'
import TextField from '@mui/material/TextField'
import Button from '@mui/material/Button'
import Typography from '@mui/material/Typography'
import Paper, { type PaperProps } from '@mui/material/Paper'
import { useSnackbar } from 'notistack'

export interface JoinRoomFormProps extends Omit<PaperProps, 'title' | 'children'> {
  title?: string
  description?: string
  autoFocus?: boolean
  /** Element used for the heading. Defaults to `h1`; use `h2` when the page already has an `h1`. */
  titleComponent?: ElementType
}

// Unknown props (sx, className, id, data-*, ref, ...) are spread to the root Paper,
// following MUI's API design conventions.
export default function JoinRoomForm({
  title = 'Join a Q&A Room',
  description = 'Enter a room name to join or create a new Q&A session.',
  autoFocus = false,
  titleComponent = 'h1',
  elevation = 3,
  sx,
  ...other
}: JoinRoomFormProps) {
  const [friendlyName, setFriendlyName] = useState('')
  const navigate = useNavigate()
  const { enqueueSnackbar } = useSnackbar()

  const handleJoinRoom = (e: React.FormEvent) => {
    e.preventDefault()
    if (!friendlyName.trim()) {
      enqueueSnackbar('Please enter a room name', { variant: 'error' })
      return
    }
    navigate(`/room/${friendlyName}`)
  }

  return (
    <Paper
      elevation={elevation}
      {...other}
      sx={[{ p: { xs: 2, sm: 4 } }, ...(Array.isArray(sx) ? sx : [sx])]}
    >
      <Typography variant="h5" component={titleComponent} gutterBottom>
        {title}
      </Typography>
      <Typography variant="body1" color="text.secondary" component="p" sx={{ mb: 2 }}>
        {description}
      </Typography>
      <Box component="form" onSubmit={handleJoinRoom} sx={{ mt: 3 }}>
        <TextField
          fullWidth
          label="Room Name"
          value={friendlyName}
          onChange={(e) => setFriendlyName(e.target.value)}
          placeholder="my-awesome-room"
          autoFocus={autoFocus}
          slotProps={{ htmlInput: { 'data-testid': 'join-room-name-input' } }}
        />
        <Button
          type="submit"
          variant="contained"
          size="large"
          fullWidth
          sx={{ mt: 2 }}
          data-testid="join-existing-room-button"
        >
          Join Room
        </Button>
      </Box>
    </Paper>
  )
}
