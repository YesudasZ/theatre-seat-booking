import { useRef, useState, type SubmitEvent } from 'react'
import { flushSync } from 'react-dom'
import { toast } from 'sonner'
import { ApiError } from '../../api/client.ts'
import { useCreateShow } from '../../api/queries.ts'
import type { Theatre } from '../../api/types.ts'
import { fieldMessage, messageFor } from '../../lib/messages.ts'
import { formatDay, formatTime, toApiDateTime } from '../../lib/time.ts'
import { Banner } from '../Banner.tsx'
import { Button } from '../Button.tsx'
import { Field } from '../Field.tsx'
import { SelectField } from '../SelectField.tsx'
import { checkShowForm, type ShowFormErrors, type ShowFormField } from './checkShowForm.ts'

type CreateShowFormProps = {
  theatres: Theatre[]
  // The theatre picked here. The page owns it, because the shows table lists the same theatre.
  theatreId: number
  onTheatreChange: (theatreId: number) => void
  // Today in India by the server's clock ("2026-12-04"): the date the form starts with.
  today: string
}

// The duration the form starts with, and goes back to after each show is added.
const defaultDuration = '150'

export function CreateShowForm({ theatres, theatreId, onTheatreChange, today }: CreateShowFormProps) {
  const createShow = useCreateShow()
  const [movieTitle, setMovieTitle] = useState('')
  const [date, setDate] = useState(today)
  const [time, setTime] = useState('')
  const [duration, setDuration] = useState(defaultDuration)
  // One message per wrong input, shown under that input.
  const [errors, setErrors] = useState<ShowFormErrors>({})
  // A problem with the show as a whole (it overlaps another show, the server could
  // not be reached), shown above the button.
  const [formError, setFormError] = useState<string | null>(null)

  const movieTitleRef = useRef<HTMLInputElement>(null)
  const dateRef = useRef<HTMLInputElement>(null)
  const timeRef = useRef<HTMLInputElement>(null)
  const durationRef = useRef<HTMLInputElement>(null)

  // Shows the messages, then puts focus on the first wrong input of the form.
  function showErrors(newErrors: ShowFormErrors) {
    // flushSync puts the messages on the page before focus moves, so a screen
    // reader reads the input together with its message.
    flushSync(() => setErrors(newErrors))
    if (newErrors.movie_title) {
      movieTitleRef.current?.focus()
    } else if (newErrors.date) {
      dateRef.current?.focus()
    } else if (newErrors.time) {
      timeRef.current?.focus()
    } else if (newErrors.duration_minutes) {
      durationRef.current?.focus()
    }
  }

  // Editing an input takes its message away; the next "Add show" checks it again.
  function clearErrors(...fields: ShowFormField[]) {
    setErrors((current) => {
      const next = { ...current }
      for (const field of fields) {
        delete next[field]
      }
      return next
    })
  }

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    setFormError(null)
    const newErrors = checkShowForm({ movieTitle, date, time, duration })
    if (Object.keys(newErrors).length > 0) {
      showErrors(newErrors)
      return
    }
    // Messages from the API's last answer go: this request gets an answer of its own.
    setErrors({})

    createShow.mutate(
      {
        theatre_id: theatreId,
        movie_title: movieTitle.trim(),
        // The admin typed India time; toApiDateTime adds the +05:30 that tells the API so.
        starts_at: toApiDateTime(date, time),
        duration_minutes: Number(duration),
      },
      {
        onSuccess: ({ show }) => {
          toast.success('Show added', {
            description: `${show.movie_title} · ${formatDay(show.starts_at)} · ${formatTime(show.starts_at)}`,
          })
          // The theatre and the date stay, ready for the next show of the day.
          setMovieTitle('')
          setTime('')
          setDuration(defaultDuration)
          movieTitleRef.current?.focus()
        },
        onError: (error) => {
          const fieldErrors = error instanceof ApiError ? errorsFromApi(error.fields) : {}
          if (Object.keys(fieldErrors).length > 0) {
            showErrors(fieldErrors)
            return
          }
          // An overlapping show (the message names it), an unknown theatre, or no connection.
          setFormError(messageFor(error, { action: 'create-show' }))
        },
      },
    )
  }

  return (
    // noValidate: the form shows its own messages, in the app's words, instead of
    // the browser's bubbles. "required" still tells screen readers what must be filled.
    <form noValidate onSubmit={handleSubmit} className="flex flex-col gap-5">
      <SelectField
        label="Theatre"
        value={String(theatreId)}
        onChange={(event) => {
          onTheatreChange(Number(event.target.value))
          // A clash in the theatre picked before says nothing about this one.
          setFormError(null)
        }}
      >
        {theatres.map((theatre) => (
          <option key={theatre.id} value={theatre.id}>
            {theatre.name}
          </option>
        ))}
      </SelectField>

      <Field
        ref={movieTitleRef}
        label="Movie name"
        required
        value={movieTitle}
        onChange={(event) => {
          setMovieTitle(event.target.value)
          clearErrors('movie_title')
        }}
        error={errors.movie_title}
      />

      {/* Side by side from the sm breakpoint. On a phone each takes the full width,
          where half of it is too narrow for a date or a time with AM/PM. */}
      <div className="grid gap-5 sm:grid-cols-2 sm:gap-3">
        <Field
          ref={dateRef}
          label="Date"
          type="date"
          required
          // The date picker greys out days that have passed. The API makes the final call.
          min={today}
          value={date}
          onChange={(event) => {
            setDate(event.target.value)
            // Date and time together make the start, so either change answers a message about it.
            clearErrors('date', 'time')
          }}
          error={errors.date}
        />
        <Field
          ref={timeRef}
          label="Start time"
          type="time"
          required
          hint="Times are in IST."
          value={time}
          onChange={(event) => {
            setTime(event.target.value)
            clearErrors('date', 'time')
          }}
          error={errors.time}
        />
      </div>

      <Field
        ref={durationRef}
        label="Duration (minutes)"
        type="number"
        inputMode="numeric"
        required
        min={30}
        max={300}
        value={duration}
        onChange={(event) => {
          setDuration(event.target.value)
          clearErrors('duration_minutes')
        }}
        error={errors.duration_minutes}
      />

      {formError !== null && (
        <Banner tone="danger" role="alert">
          {formError}
        </Banner>
      )}

      <Button type="submit" pending={createShow.isPending}>
        Add show
      </Button>
    </form>
  )
}

// The API names the wrong fields by their JSON names. starts_at goes under the
// start time: the form's own checks already caught a date or time that is not
// valid, so from the API it means the start is in the past.
function errorsFromApi(fields: Record<string, string>): ShowFormErrors {
  const errors: ShowFormErrors = {}
  if ('movie_title' in fields) {
    errors.movie_title = fieldMessage('movie_title')
  }
  if ('starts_at' in fields) {
    errors.time = fieldMessage('starts_at')
  }
  if ('duration_minutes' in fields) {
    errors.duration_minutes = fieldMessage('duration_minutes')
  }
  return errors
}
