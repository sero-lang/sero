import core [-> derive format Empty]
import core/testing [describe test all eq neq ok is_false]

derive [Eq ToStr]
    struct Blob {
        :tag Str
        :data Bytes
    }

anno show_generic [a] Str (where (ToStr a))
defn show_generic [x]
    x.to_str

describe "Bytes primitive"
    test "Str.to_bytes, count, nth, slice, concat, index_of"
        let b ("hello".to_bytes)
        let empty ("".to_bytes)
        let emoji ("🚀".to_bytes)
        all
            eq (b.count) 5
            eq (empty.count) 0
            eq (emoji.count) 4
            ok (empty.empty?)
            is_false (b.empty?)
            eq (b.nth 0) (Some 104)
            eq (b.nth 4) (Some 111)
            eq (b.nth (1.neg)) None
            eq (b.nth 5) None
            eq (b.slice 1 4) (Some ("ell".to_bytes))
            eq (b.slice 2 2) (Some empty)
            eq (b.slice 0 5) (Some b)
            eq (b.slice (1.neg) 2) None
            eq (b.slice 3 2) None
            eq (b.slice 0 6) None
            eq (b.concat ("!".to_bytes)) ("hello!".to_bytes)
            eq (empty.concat b) b
            eq (b.concat empty) b
            eq (b.index_of ("ll".to_bytes)) (Some 2)
            eq (b.index_of empty) (Some 0)
            eq (b.index_of ("xyz".to_bytes)) None

    test "bytes constructor validates 0..255 and round-trips UTF-8"
        let ok_b (bytes [72 105])
        let empty_b (bytes [])
        let low_err (bytes [0 (1.neg)])
        let high_err (bytes [255 256])
        all
            eq ok_b (Ok ("Hi".to_bytes))
            eq empty_b (Ok ("".to_bytes))
            ok (low_err.error?)
            ok (high_err.error?)
            eq ((ok_b.unwrap_or ("".to_bytes)).to_utf8) (Ok "Hi")

    test "to_utf8 returns Utf8Error with exact byte offset and to_utf8_lossy replaces invalid bytes"
        let bad ((bytes [104 105 255 33]).unwrap_or ("".to_bytes))
        let res (bad.to_utf8)
        let err_info
            match res
                (Ok _)
                    [(1.neg) ""]
                (Error e)
                    [(e :offset) (e.message)]
        let mapped (res.map_err Utf8Error.message)
        all
            eq err_info [2 "invalid UTF-8 at byte 2"]
            eq mapped (Error "invalid UTF-8 at byte 2")
            eq ((bad.to_utf8_lossy).to_bytes) ((bytes [104 105 239 191 189 33]).unwrap_or ("".to_bytes))
            eq (Utf8Error {:offset 2}) (Utf8Error {:offset 2})
            neq (Utf8Error {:offset 2}) (Utf8Error {:offset 3})
            eq ((Utf8Error {:offset 2}).to_str) "(Utf8Error {:offset 2})"

    test "Eq, ToStr, format, derive, and generic where (ToStr a) dispatch cleanly"
        let b ("hi".to_bytes)
        let blob1 (Blob {:tag "raw" :data b})
        let blob2 (Blob {:tag "raw" :data ("hi".to_bytes)})
        let blob3 (Blob {:tag "raw" :data ("bye".to_bytes)})
        all
            eq b ("hi".to_bytes)
            neq b ("HI".to_bytes)
            eq (b.to_str) "Bytes[68 69]"
            eq (("".to_bytes).to_str) "Bytes[]"
            eq (show_generic b) "Bytes[68 69]"
            eq (format "raw={}" b) "raw=Bytes[68 69]"
            eq blob1 blob2
            neq blob1 blob3
            eq (blob1.to_str) "(Blob {:data Bytes[68 69] :tag raw})"
