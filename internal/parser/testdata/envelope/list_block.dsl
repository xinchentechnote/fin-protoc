options {
    GoPackage = "envelope";
    GoModule = "fin-protoc-codegen-verify/envelope";
    JavaPackage = "com.test.envelope";
    LittleEndian = true;
}

root packet ListBlock {
    i16 Length @lengthOf(Payload),
    repeat u16 Payload,
}
