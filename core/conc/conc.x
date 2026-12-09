; Structured concurrency primitives for lm.
; Backed by Go runtime hooks (__conc_*) injected by evaluator/conc_preload.go.
; This module also exports built-in parameterized types and error enums:
;   Scope, Task, Chan, SelectCase, SendError (ChannelClosed), TimeoutError (TimedOut, Failed).

let with_scope __conc_with_scope
let with_scope_timeout __conc_with_scope_timeout
let chan __conc_chan
let sleep __conc_sleep
let with_finally __conc_with_finally
let on_recv __conc_on_recv
let on_send __conc_on_send
let on_after __conc_on_after
let select_run __conc_select_run
