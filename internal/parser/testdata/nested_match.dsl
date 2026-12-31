options {
    GoPackage = "nested";
    GoModule = "fin-protoc-codegen-verify/nested";
    JavaPackage = "com.test.nested";
    LittleEndian = true;
}

// Both levels use Body. The selected keys must be 5 and 7, and the
// decoder must resume after each child before reading the next field.
root packet NestedFrame {
    u16 Kind,
    match Kind as Body {
        5: NestedGroup,
    },
    repeat NestedTrade Trades,
    u8 Tail,
}

packet NestedGroup {
    u16 Code,
    match Code as Body {
        7: NestedTrade,
    },
    u8 Flags,
}

packet NestedTrade {
    u32 Price,
}
