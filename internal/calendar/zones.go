package calendar

// Events go by named time zones (Draft.Check, the times of a series), read from the time zone
// database. Not every computer has one Go can read: Windows keeps its zones in a form of its
// own, and Go's copy is found only where Go is installed. So the database comes with the app.
import (
	_ "time/tzdata" // the time zone database, for computers without one Go can read
)
