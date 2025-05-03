import React, { useEffect, useState } from "react";
import BotControls from "./components/BotControls";
import ParamsForm from "./components/ParamsForm";

export default function App() {


    const [tpPrice, setTpPrice] = useState(null); // ← добавляем это
    const [longsStopPrice, setLongsStopPrice] = useState(null);
    const [marketEntry, setMarketEntry] = useState(false);

    const fetchStatus = async () => {
        const res = await fetch("http://localhost:8080/api/status");
        const data = await res.json();
        setTpPrice(data.tp_price || null);
        setLongsStopPrice(data.longs_stop_price || null);
    };

    useEffect(() => {
        fetchStatus(); // ← загружаем при запуске
    }, []);

    const api = (path, method = "POST", body) =>
        fetch(`http://localhost:8080${path}`, {
            method,
            headers: { "Content-Type": "application/json" },
            body: body ? JSON.stringify(body) : undefined,
        }).then(() => fetchStatus()); // обновляем TP_PRICE после любого действия

    return (
        <div>
            <h1>BTC Hedge Controller</h1>
            <BotControls
                onStart={() =>
                    api("/api/start", "POST", {
                        market_entry: marketEntry, // ✅ передаём на сервер
                    })
                }
                onStop={() => api("/api/stop")}
                onCloseAll={() => {
                    alert("Close all handler is not implemented on backend yet.");
                }}
            />
            <ParamsForm
                onSubmit={async (data) => {
                    // сохраняем для старта
                    setMarketEntry(data.market_entry);

                    await fetch("http://localhost:8080/api/set-limit", {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({ limit_price: data.limit_price }),
                    });

                    await fetch("http://localhost:8080/api/set-tp", {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({ tp_percent: data.tp_percent }),
                    });

                    await fetch("http://localhost:8080/api/set-direction", {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({ direction: data.direction }),
                    });

                    await fetch("http://localhost:8080/api/set-lossfix", {
                        method: "POST",
                        headers: { "Content-Type": "application/json" },
                        body: JSON.stringify({
                            loss_fix: data.loss_fix,
                            loss_fix_mode: data.loss_fix_mode,
                        }),
                    });

                    fetchStatus();
                }}
            />


            {tpPrice && (
                <p style={{ marginTop: "1rem", fontWeight: "bold" }}>
                    🎯 Тейк-Профит Цена: <span style={{ color: "green" }}>{tpPrice.toFixed(2)} USDT</span>
                </p>
            )}

            {longsStopPrice && (
                <p style={{ marginTop: "0.5rem", fontWeight: "bold", color: "red" }}>
                    🔻 Лонги будут закрыты при цене: {longsStopPrice.toFixed(2)} USDT
                </p>
            )}


        </div>
    );
}
