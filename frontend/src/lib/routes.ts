import type { Booking, ChosenSeat } from "./data";

// What each history entry keeps, so Back, Forward and refresh return with the same seats.
// pushed marks entries the app added, which a back button can safely return from. counts is how many of each ticket
// type, by ID, the tickets page has.
export type Entry = { seats?: ChosenSeat[]; counts?: Record<string, number>; booking?: Booking; pushed?: boolean };
