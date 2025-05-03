import React, { useState } from "react";

export default function ParamsForm({ onSubmit }) {
    const [limitPrice, setLimitPrice] = useState("");
    const [tpPercent, setTpPercent] = useState("");
    const [direction, setDirection] = useState("down");
    const [lossFix, setLossFix] = useState(""); // 👈
    const [lossFixMode, setLossFixMode] = useState("usd"); // 👈
    const [marketEntry, setMarketEntry] = useState(false);

    return (
        <form
            onSubmit={(e) => {
                e.preventDefault();
                onSubmit({
                    limit_price: parseFloat(limitPrice),
                    tp_percent: parseFloat(tpPercent),
                    direction: direction,
                    loss_fix: parseFloat(lossFix),
                    loss_fix_mode: lossFixMode,
                    market_entry: marketEntry,
                });
            }}
        >
            <input
                placeholder="LIMIT_PRICE"
                type="number"
                value={limitPrice}
                onChange={(e) => setLimitPrice(e.target.value)}
            />
            <label style={{ display: "block", marginTop: "1rem" }}>
                <input
                    type="checkbox"
                    checked={marketEntry}
                    onChange={(e) => setMarketEntry(e.target.checked)}
                />
                Войти в рынок сразу (market entry)
            </label>
            <input
                placeholder="TP_PERCENT"
                type="number"
                value={tpPercent}
                onChange={(e) => setTpPercent(e.target.value)}
            />
            <select value={direction} onChange={(e) => setDirection(e.target.value)}>
                <option value="down">⬇ вниз</option>
                <option value="up">⬆ вверх</option>
            </select>
            <input
                placeholder="LOSS_FIX"
                type="number"
                value={lossFix}
                onChange={(e) => setLossFix(e.target.value)}
            />
            <select value={lossFixMode} onChange={(e) => setLossFixMode(e.target.value)}>
                <option value="usd">USD</option>
                <option value="percent">%</option>
            </select>

            <button type="submit">💾 Обновить</button>
        </form>
    );
}
