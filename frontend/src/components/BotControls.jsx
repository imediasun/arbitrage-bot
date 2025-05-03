import React from "react";

export default function BotControls({ onStart, onStop, onCloseAll }) {
    return (
        <div className="bot-controls">
            <button onClick={onStart}>▶ Старт</button>
            <button onClick={onStop}>⏹ Стоп</button>
            <button onClick={onCloseAll}>❌ Закрыть все</button>

        </div>
    );
}
