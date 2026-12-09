import core/fs [read_file exists?]
import core/testing [describe test eq ok]

describe "core/fs"
    test "exists? reports true for existing files and false for missing files"
        eq (exists? "main.go") true
        eq (exists? "__definitely_missing_file_99999.x") false

    test "read_file reads an existing file"
        match (read_file "core/fs/fs.x")
            (Error msg)
                ok false
            (Ok content)
                ok (content.includes? "defn read_file")

    test "read_file returns Error for missing file"
        match (read_file "__definitely_missing_file_99999.x")
            (Error msg)
                ok ((msg.count).> 0)
            (Ok _)
                ok false
