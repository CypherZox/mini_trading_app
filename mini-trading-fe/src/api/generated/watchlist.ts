// Generated from specs/004-watchlist/contracts/watchlist.openapi.yaml by `npm run gen:api`. Do not edit.

export interface paths {
    "/v1/watchlist": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** The user's watchlist, newest added first */
        get: operations["listWatchlist"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/watchlist/{symbol}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 1 to 15 letters, digits, "." or "-", not only dots. Case doesn't matter; it is stored and returned upper-case. */
                symbol: components["parameters"]["Symbol"];
            };
            cookie?: never;
        };
        get?: never;
        /** Add a symbol. Adding one that is already there succeeds and changes nothing. */
        put: operations["addToWatchlist"];
        post?: never;
        /** Remove a symbol. Removing one that isn't there succeeds and changes nothing. */
        delete: operations["removeFromWatchlist"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /**
         * @example {
         *       "items": [
         *         {
         *           "symbol": "NVDA",
         *           "addedAt": 1797469140059
         *         },
         *         {
         *           "symbol": "BRK.B",
         *           "addedAt": 1797382740059
         *         }
         *       ]
         *     }
         */
        Watchlist: {
            /** @description Newest added first. Always an array, empty when nothing is saved. */
            items: components["schemas"]["Item"][];
        };
        Item: {
            symbol: string;
            /**
             * Format: int64
             * @description ms since epoch; doesn't change when the symbol is added again
             */
            addedAt: number;
        };
        Error: {
            error: {
                /** @enum {string} */
                code: "invalid_symbol" | "watchlist_full" | "unauthorized" | "internal";
                message: string;
                requestId?: string;
            };
        };
    };
    responses: {
        /** @description The whole watchlist after the request */
        Watchlist: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Watchlist"];
            };
        };
        /** @description The symbol doesn't match the format. Nothing changed. */
        InvalidSymbol: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "invalid_symbol",
                 *         "message": "Use 1 to 15 letters, digits, \".\" or \"-\".",
                 *         "requestId": "5GQ3EXAMPLE"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description 24 symbols are saved and this one is new. Nothing changed. */
        WatchlistFull: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                /**
                 * @example {
                 *       "error": {
                 *         "code": "watchlist_full",
                 *         "message": "Your watchlist can hold up to 24 symbols. Remove one to add another.",
                 *         "requestId": "5GQ3EXAMPLE"
                 *       }
                 *     }
                 */
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Missing, malformed, expired or altered access token, or a user that no longer exists */
        Unauthorized: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "WWW-Authenticate": components["headers"]["Challenge"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Unexpected failure; no details are given */
        Internal: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
    };
    parameters: {
        /** @description 1 to 15 letters, digits, "." or "-", not only dots. Case doesn't matter; it is stored and returned upper-case. */
        Symbol: string;
    };
    requestBodies: never;
    headers: {
        RequestID: string;
        NoStore: "no-store";
        /** @description Bearer when the header is missing, otherwise Bearer error="invalid_token" */
        Challenge: string;
    };
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    listWatchlist: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Watchlist"];
            401: components["responses"]["Unauthorized"];
            500: components["responses"]["Internal"];
        };
    };
    addToWatchlist: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 1 to 15 letters, digits, "." or "-", not only dots. Case doesn't matter; it is stored and returned upper-case. */
                symbol: components["parameters"]["Symbol"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Watchlist"];
            400: components["responses"]["InvalidSymbol"];
            401: components["responses"]["Unauthorized"];
            409: components["responses"]["WatchlistFull"];
            500: components["responses"]["Internal"];
        };
    };
    removeFromWatchlist: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description 1 to 15 letters, digits, "." or "-", not only dots. Case doesn't matter; it is stored and returned upper-case. */
                symbol: components["parameters"]["Symbol"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["Watchlist"];
            400: components["responses"]["InvalidSymbol"];
            401: components["responses"]["Unauthorized"];
            500: components["responses"]["Internal"];
        };
    };
}
