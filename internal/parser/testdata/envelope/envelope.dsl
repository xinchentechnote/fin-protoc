options {
    GoPackage = "envelope";
    GoModule = "fin-protoc-codegen-verify/envelope";
    JavaPackage = "com.test.envelope";
    LittleEndian = true;
}

packet Trade {
    u32 Price,
}

packet Cancel {
    u8 Code,
}

root packet Envelope {
    u16 Length @lengthOf(Body),
    char Kind,
    match Kind as Body {
        010: Trade, // Decimal 10, even with a leading zero.
        255: Cancel,
        42: Trade, // A second key for the first variant.
    },
}
