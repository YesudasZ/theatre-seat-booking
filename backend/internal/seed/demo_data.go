package seed

// This file is the demo data itself: the theatres with their seat layouts and
// show times, and the film titles. The code that writes it to the database is
// in seed.go.
//
// The data comes from functions and not from package-level variables, because
// the project keeps no global state.

// theatre describes one demo theatre.
type theatre struct {
	name     string
	location string
	// rowBlocks is the seat layout, from the screen to the back.
	rowBlocks []rowBlock
	// showTimes are the times at which a show starts, the same on every day.
	showTimes []showTime
	// firstTitleIndex says where in movieTitles this theatre begins today. The
	// three theatres begin at different places (0, 3 and 5), so on any one day
	// no two of them show the same film.
	firstTitleIndex int
}

// rowBlock is a group of rows that lie directly behind one another and all
// have the same seats.
type rowBlock struct {
	// rowLabels holds one label per row, the row nearest the screen first.
	rowLabels []string
	// firstGridRow is the grid row of the first label. Every further label
	// lies one grid row behind the one before it.
	firstGridRow int
	// gridColumns holds the grid column of seat 1, then of seat 2, and so on.
	// A column number that is left out stays empty in every row of the block:
	// that gap is an aisle.
	gridColumns []int
}

// showTime is a time of day on the clocks of the app time zone.
type showTime struct {
	hour   int
	minute int
}

// demoTheatres returns the three theatres of the demo.
func demoTheatres() []theatre {
	// Four shows a day. Each lasts 150 minutes and the next one starts 195
	// minutes after it, so two shows of one theatre never overlap.
	fourShowsADay := []showTime{
		{hour: 10, minute: 0},
		{hour: 13, minute: 15},
		{hour: 16, minute: 30},
		{hour: 19, minute: 45},
	}

	return []theatre{
		{
			name:     "Lakeside Cinema",
			location: "Marine Drive, Kochi",
			// 100 seats: rows A to J with ten seats each. Grid column 6 is left
			// out, so an aisle runs between seat 5 and seat 6.
			rowBlocks: []rowBlock{
				{
					rowLabels:    []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"},
					firstGridRow: 1,
					gridColumns:  []int{1, 2, 3, 4, 5, 7, 8, 9, 10, 11},
				},
			},
			showTimes:       fourShowsADay,
			firstTitleIndex: 0,
		},
		{
			name:     "Hilltop Talkies",
			location: "Indiranagar, Bengaluru",
			// 88 seats. Rows A and B have eight seats in the middle of the
			// 14 columns. Grid row 3 has no seats: it is the cross-aisle.
			// Rows C to H have twelve seats, with aisles at columns 4 and 11.
			rowBlocks: []rowBlock{
				{
					rowLabels:    []string{"A", "B"},
					firstGridRow: 1,
					gridColumns:  []int{4, 5, 6, 7, 8, 9, 10, 11},
				},
				{
					rowLabels:    []string{"C", "D", "E", "F", "G", "H"},
					firstGridRow: 4,
					gridColumns:  []int{1, 2, 3, 5, 6, 7, 8, 9, 10, 12, 13, 14},
				},
			},
			showTimes:       fourShowsADay,
			firstTitleIndex: 3,
		},
		{
			name:     "Studio 24",
			location: "Fort Kochi",
			// 24 seats: rows A to D with six seats each and no aisle.
			rowBlocks: []rowBlock{
				{
					rowLabels:    []string{"A", "B", "C", "D"},
					firstGridRow: 1,
					gridColumns:  []int{1, 2, 3, 4, 5, 6},
				},
			},
			// Only one show a day. The rest of the day stays free, so a new
			// show can be added to this theatre without overlapping another.
			showTimes:       []showTime{{hour: 13, minute: 15}},
			firstTitleIndex: 5,
		},
	}
}

// movieTitles returns the six films of the demo. All of them are invented.
func movieTitles() []string {
	return []string{
		"Paper Boats",
		"Midnight Local",
		"The Last Monsoon",
		"Signal Lost",
		"Salt & Thunder",
		"Second Innings",
	}
}
