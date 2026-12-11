; Structured concurrency primitives for lm.
; Backed by Go runtime hooks (__conc_*) injected by evaluator/conc_preload.go.
; This module also exports built-in parameterized types and error enums:
;   Scope, Task, Chan, SelectCase, SendError (ChannelClosed), TimeoutError (TimedOut, Failed).

;; Runs a structured concurrency scope, waiting for all spawned child tasks before returning.
let with_scope __conc_with_scope
;; Runs a structured concurrency scope with a timeout in milliseconds, cancelling remaining tasks on expiry.
let with_scope_timeout __conc_with_scope_timeout
;; Creates a typed bounded channel with the given buffer capacity.
let chan __conc_chan
;; Sleeps for the specified number of milliseconds, waking early if the enclosing task is cancelled.
let sleep __conc_sleep
;; Executes a body thunk and guarantees a shielded cleanup thunk runs on normal exit, Error, or cancellation.
let with_finally __conc_with_finally
;; Constructs a select case that triggers when a value is received from a channel.
let on_recv __conc_on_recv
;; Constructs a select case that triggers when a value is sent to a channel.
let on_send __conc_on_send
;; Constructs a select case that triggers after the specified timeout in milliseconds.
let on_after __conc_on_after
;; Waits until one of the provided SelectCase arms becomes ready and returns its handler's result.
let select_run __conc_select_run
