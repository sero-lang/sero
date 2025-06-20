defmacro defn [name args ..body]
	`let ~name (fn ~args ~..body)

defmacro cond [..body]
	let first (car body)
	let rest (cdr body)
	`if ~(car first) (do ~..(cdr first)) ~(if (= nil (car rest)) nil (eval (cons 'cond rest)))
