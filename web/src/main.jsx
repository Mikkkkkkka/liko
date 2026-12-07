import React, { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import './style.css'

function App() {
  const [status, setStatus] = useState('Проверяем соединение')

  useEffect(() => {
    const controller = new AbortController()
    fetch('/api/health', { signal: controller.signal })
      .then(response => { if (!response.ok) throw new Error('API error'); return response.json() })
      .then(data => setStatus(data.status === 'ok' ? 'API доступен' : 'Неизвестный ответ API'))
      .catch(error => { if (error.name !== 'AbortError') setStatus('Нет соединения с API') })
    return () => controller.abort()
  }, [])

  return <main>
    <header><span className="brand">LIKO <small> / MINECRAFT SERVER</small></span><span className="status">{status}</span></header>
    <section className="hero"><p className="eyebrow">ПАНЕЛЬ УПРАВЛЕНИЯ</p><h1>Ваш сервер.<br /><em>Ваши правила.</em></h1><p className="intro">Миры, сборки и друзья — всё в одном месте.</p></section>
    <section className="notice"><span className="icon">✳</span><div><h2>Первые шаги</h2><p>Основа сервиса готова. Управление профилями, мирами и доступом появится на следующих этапах разработки.</p></div></section>
    <section className="cards">{[['01', 'Профили', 'Создавайте отдельные сборки с собственными модами и настройками.'], ['02', 'Миры', 'Переключайтесь между мирами внутри каждой сборки.'], ['03', 'Для друзей', 'Подготовьте клиентскую сборку для Prism Launcher.']].map(([number, title, description]) => <article key={number}><span>{number} / СКОРО</span><h2>{title}</h2><p>{description}</p></article>)}</section>
    <footer>LIKO <span>Создано для совместной игры</span></footer>
  </main>
}

createRoot(document.getElementById('root')).render(<App />)
