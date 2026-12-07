// Package report lets a command handler say "this failed, I carried
// on". Report a non-fatal error with [Error]; the reporter installed
// on the context decides where it goes. The default reporter writes
// one redacted warn-level record through kit's logger. Reporting never
// panics and never changes the command's exit code.
package report
