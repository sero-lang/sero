; comment
; file_a.x
; struct creates a multi function with same name as field
type User {
    :name Str
}

type rename [User Str] User
defn rename [user new_name]
    user :name new_name