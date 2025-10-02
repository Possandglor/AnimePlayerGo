import React, { useState, useEffect } from 'react';
import './App.css';

function App() {
    const [animeList, setAnimeList] = useState([]);
    const [loadingMessage, setLoadingMessage] = useState("Ожидание авторизации...");
    const [playerUrl, setPlayerUrl] = useState("");
    const [authStatus, setAuthStatus] = useState("Ожидание авторизации...");
    const [isAuthorized, setIsAuthorized] = useState(false);

    useEffect(() => {
        // Слушаем событие успешной авторизации
        window.runtime.EventsOn("auth_success", () => {
            console.log("Authorization successful! Starting to stream anime list...");
            setAuthStatus("Авторизация прошла успешно!");
            setIsAuthorized(true);
            setLoadingMessage("Загрузка списка аниме...");
            setAnimeList([]); // Очищаем список перед загрузкой нового
            window.backend.Backend.StreamAnimeList();
        });

        // Слушаем событие загрузки каждого элемента аниме
        window.runtime.EventsOn("anime_item_loaded", (anime) => {
            console.log("DEBUG (Frontend): Received anime object:", anime);
            setAnimeList(prevList => {
                if (!prevList.some(item => item.ID === anime.ID)) {
                    return [...prevList, anime];
                }
                return prevList;
            });
            setLoadingMessage("");
        });

        // Слушаем событие завершения загрузки списка
        window.runtime.EventsOn("anime_list_complete", (message) => {
            console.log("Anime list streaming complete:", message);
            setLoadingMessage(message);
            if (animeList.length === 0) {
                setLoadingMessage("Список аниме пуст.");
            }
        });

        // Очистка слушателей событий при размонтировании компонента
        return () => {
            window.runtime.EventsOff("auth_success");
            window.runtime.EventsOff("anime_item_loaded");
            window.runtime.EventsOff("anime_list_complete");
        };
    }, [isAuthorized, animeList]);

    const handleAuthorizeClick = () => {
        setAuthStatus("Открытие окна авторизации...");
        window.backend.Backend.Authorize();
    };

    const handleWatchClick = (shikimoriID, episode) => {
        window.backend.Backend.GetKodikPlayerURL(shikimoriID, episode)
            .then(url => {
                console.log("Kodik Player URL:", url);
                setPlayerUrl(url);
            })
            .catch(err => {
                console.error("Error getting Kodik player URL:", err);
                setPlayerUrl(`<p style="color: red;">Ошибка загрузки плеера: ${err.message}</p>`);
            });
    };

    const handleIncrementClick = (animeID) => {
        console.log(`Нажата кнопка '+1 эпизод' для аниме ID: ${animeID}`);
        window.backend.Backend.IncrementEpisode(animeID)
            .then(() => {
                console.log(`Эпизод для аниме ID ${animeID} успешно увеличен.`);
            })
            .catch(err => {
                console.error(`Ошибка при увеличении эпизода для аниме ID ${animeID}:`, err);
            });
    };

    return (
        <div id="app">
            <h1>KodikPlayer</h1>

            <div id="auth-status">
                <p style={{ color: authStatus.includes("успешно") ? 'green' : 'orange' }}>{authStatus}</p>
                {!isAuthorized && (
                    <button onClick={handleAuthorizeClick} style={{ marginTop: '10px', padding: '10px 20px', cursor: 'pointer', backgroundColor: '#28a745', color: 'white', border: 'none', borderRadius: '5px' }}>
                        Авторизоваться
                    </button>
                )}
            </div>

            {isAuthorized && (
                <div id="anime-list-container">
                    <h2>Ваш список аниме</h2>
                    <ul id="anime-list">
                        {animeList.length === 0 && loadingMessage && <li>{loadingMessage}</li>}
                        {animeList.map(anime => (
                            <li key={anime.ID}> 
                                <span>{anime.Title} (Эпизоды: ${anime.Episodes})</span>
                                <button onClick={() => handleWatchClick(anime.ShikimoriID, 1)}>Смотреть</button>
                                <button onClick={() => handleIncrementClick(anime.ID)}>+1 эпизод</button>
                            </li>
                        ))}
                    </ul>
                    {loadingMessage && animeList.length > 0 && <p>{loadingMessage}</p>}
                </div>
            )}

            {isAuthorized && (
                <div id="player-container">
                    <h2>Плеер</h2>
                    {playerUrl ? (
                        playerUrl.startsWith("<p") ? (
                            <div dangerouslySetInnerHTML={{ __html: playerUrl }} />
                        ) : (
                            <iframe src={playerUrl} width="800" height="450" frameBorder="0" allowFullScreen></iframe>
                        )
                    ) : (
                        <p>Выберите аниме, чтобы начать просмотр.</p>
                    )}
                </div>
            )}
        </div>
    );
}

export default App;