/** Why a call was refused. The codes are the same in every language. */
export type TimeErrorCode =
  | "invalid_zone"
  | "invalid_date"
  | "invalid_time"
  | "invalid_option"
  | "skipped_time"
  | "doubled_time"
  | "unrecognized"
  | "out_of_range";

export class TimeError extends Error {
  readonly code: TimeErrorCode;

  constructor(code: TimeErrorCode, detail: string) {
    super(`${code}: ${detail}`);
    this.name = "TimeError";
    this.code = code;
  }
}
