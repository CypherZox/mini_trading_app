// Generated from specs/005-price-history/contracts/bars.openapi.yaml by `npm run gen:api`. Do not edit.

export interface paths {
    "/v1/instruments/{symbol}/bars": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Price history for one instrument
         * @description Send one of `period`, `resolution` + `from` + `to`, or `resolution` + `before`. The cursor returns up to 200 available candles strictly before that time, oldest first. Use the returned from as the next exclusive cursor. An empty cursor page has from=0. Only explicit windows are subject to the 2,000-interval limit. The server decides whether the symbol is a US stock or a crypto pair. Stock windows follow trading sessions (pre-market to after-hours); crypto windows are trailing. The reported window is the one actually used, after moving and rounding to the resolution, so its `to` can be up to one bar after the present moment.
         */
        get: {
            parameters: {
                query?: {
                    period?: components["schemas"]["Period"];
                    /** @description Required with before or with from and to. 1Min is accepted here only (feature 006). */
                    resolution?: components["schemas"]["Resolution"];
                    /** @description Exclusive Unix seconds for older chart bars. Use the previous response start and resolution except 1Min. */
                    before?: number;
                    /** @description Window start, Unix seconds, inclusive. Required with resolution and to. */
                    from?: number;
                    /** @description Window end, Unix seconds, exclusive. At most 60 seconds in the future. */
                    to?: number;
                };
                header?: never;
                path: {
                    /** @description 1 to 15 letters, digits, "." or "-"; case-insensitive. Crypto pairs without a separator, e.g. BTCUSD. */
                    symbol: string;
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description Bars, oldest first. Empty when the symbol is unknown or nothing traded. */
                200: {
                    headers: {
                        "Cache-Control"?: "no-store";
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Bars"];
                    };
                };
                /** @description Invalid request. */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description Missing or invalid access token. */
                401: {
                    headers: {
                        "WWW-Authenticate"?: "Bearer";
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description Unexpected error. */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description Market data is busy or unavailable and no kept copy exists. */
                503: {
                    headers: {
                        /** @description Seconds to wait before retrying. */
                        "Retry-After"?: number;
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /** @enum {string} */
        Period: "1D" | "1W" | "1M" | "3M" | "1Y" | "5Y";
        /**
         * @description 1Min is accepted only in an explicit window (resolution + from + to), never chosen by a period; a window may hold at most 2,000 minutes. It lets the app load the current candle's minutes before live minute candles (GET /v1/stream, channel bars, feature 006) take over.
         * @enum {string}
         */
        Resolution: "1Min" | "5Min" | "30Min" | "1Hour" | "1Day" | "1Week";
        Bars: {
            /** @description Upper-cased */
            symbol: string;
            /** @description The requested period, or null for an explicit window or cursor. */
            period: components["schemas"]["Period"] | null;
            resolution: components["schemas"]["Resolution"];
            /**
             * Format: int64
             * @description Window start used
             */
            from: number;
            /**
             * Format: int64
             * @description Window end used
             */
            to: number;
            /** @description Period and cursor pages report whether earlier candles exist. Explicit windows only report whether points are present. */
            hasMore: boolean;
            points: components["schemas"]["Point"][];
        };
        Point: {
            /**
             * Format: int64
             * @description Bar start
             */
            time: number;
            open: number;
            high: number;
            low: number;
            close: number;
            /** @description Fractional for crypto. */
            volume: number;
            /** Format: int64 */
            tradeCount: number;
            vwap: number;
        };
        Error: {
            error: {
                /** @enum {string} */
                code: "invalid_symbol" | "invalid_query" | "invalid_period" | "invalid_resolution" | "invalid_window" | "window_too_large" | "unauthorized" | "market_data_busy" | "market_data_unavailable" | "internal";
                message: string;
                requestId: string;
            };
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export type operations = Record<string, never>;
