// Generated from specs/002-home-list/contracts/instruments.openapi.yaml by `npm run gen:api`. Do not edit.

export interface paths {
    "/v1/instruments": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Watchlist (newest first) followed by the most active stocks, 24 items at most */
        get: operations["listInstruments"];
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
        InstrumentList: {
            items: components["schemas"]["Instrument"][];
            /**
             * Format: int64
             * @description Alpaca's last_updated in ms since epoch; null when the ranking wasn't available or wasn't needed
             */
            mostActiveAsOf: number | null;
            warnings: "most_active_unavailable"[];
        };
        Instrument: {
            symbol: string;
            /** @enum {string} */
            section: "watchlist" | "most_active";
            mostActive: components["schemas"]["MostActive"];
        };
        /** @description null for watchlist symbols that aren't in the ranking */
        MostActive: {
            rank: number;
            /** Format: int64 */
            volume: number;
            /** Format: int64 */
            tradeCount: number;
        } | null;
        Error: {
            error: {
                code: string;
                message: string;
                requestId?: string;
            };
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: {
        RequestID: string;
    };
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    listInstruments: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Home list */
            200: {
                headers: {
                    "X-Request-ID": components["headers"]["RequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InstrumentList"];
                };
            };
            /** @description Missing or invalid token */
            401: {
                headers: {
                    "X-Request-ID": components["headers"]["RequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Error"];
                };
            };
            /** @description The watchlist couldn't be read */
            500: {
                headers: {
                    "X-Request-ID": components["headers"]["RequestID"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Error"];
                };
            };
        };
    };
}
