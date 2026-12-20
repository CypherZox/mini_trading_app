declare const brand: unique symbol;

/** Makes structurally identical types distinct. It exists only at compile time. */
export type Brand<Value, Name extends string> = Value & { readonly [brand]: Name };
