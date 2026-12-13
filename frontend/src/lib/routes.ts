import type { Booking, ChosenSeat } from "./data";

// What each history entry keeps, so Back, Forward and refresh return with the same seats.
// pushed marks entries the app added, which a back button can safely return from.
export type Entry = { seats?: ChosenSeat[]; booking?: Booking; pushed?: boolean };
