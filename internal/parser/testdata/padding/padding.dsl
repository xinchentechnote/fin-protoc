options {
    GoPackage = "padding";
    GoModule = "fin-protoc-codegen-verify/padding";
}

MetaData Common {
    char[4] Code,
    Code Alias,
}

root packet Example {
    Code First,
    @leftPad('0')
    Alias Second,
    Code Third,
}
