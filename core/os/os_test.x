import core/os [args env]
import core/testing [describe test all eq is_none]

describe "core/os"
    test "args defaults to an empty vector in tests"
        eq (args) []

    test "env returns None for unset environment variables"
        is_none (env "LM_TEST_DEFINITELY_UNSET_VAR_99999")
