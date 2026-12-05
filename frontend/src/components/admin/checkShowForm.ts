import { fieldMessage, invalidDateTimeText } from '../../lib/messages.ts'
import { toApiDateTime } from '../../lib/time.ts'

// The inputs of the create-show form that can hold a mistake.
export type ShowFormField = 'movie_title' | 'date' | 'time' | 'duration_minutes'

// What the admin typed, as the inputs give it.
export type ShowFormValues = {
  movieTitle: string
  // "2026-12-05" from the date input, or "" when it is empty.
  date: string
  // "18:30" from the time input, or "" when it is empty.
  time: string
  // The duration input's text, for example "150".
  duration: string
}

// One message per input that is wrong; an input that is fine has no entry.
export type ShowFormErrors = Partial<Record<ShowFormField, string>>

// The API's own rules, checked before sending, so a mistake shows at once and in
// the words the API's answer would get. The API still checks everything itself.
export function checkShowForm(values: ShowFormValues): ShowFormErrors {
  const errors: ShowFormErrors = {}

  // 1 to 120 characters after trimming. [...text] splits the text into characters
  // the way the API counts them; .length would count most emoji as two.
  const titleLength = [...values.movieTitle.trim()].length
  if (titleLength < 1 || titleLength > 120) {
    errors.movie_title = fieldMessage('movie_title')
  }

  // Date and time make one start, so when both are empty one message covers
  // both: it goes under the date, the first of the two.
  if (values.date === '') {
    errors.date = invalidDateTimeText
  } else if (values.time === '') {
    errors.time = invalidDateTimeText
  }
  // Both are filled in but may still not make a real moment, for example in a
  // browser that shows a plain text box instead of a date picker.
  if (values.date !== '' && values.time !== '' && Number.isNaN(Date.parse(toApiDateTime(values.date, values.time)))) {
    errors.date = invalidDateTimeText
  }

  // A whole number of minutes from 30 to 300. Number("") is 0, so an empty input fails too.
  const minutes = Number(values.duration)
  if (!Number.isInteger(minutes) || minutes < 30 || minutes > 300) {
    errors.duration_minutes = fieldMessage('duration_minutes')
  }

  return errors
}
