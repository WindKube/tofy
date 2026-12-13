import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

void createInertiaApp({
    serverHead: true,
    title: (title) => (title ? `${title} · Tofy` : 'Tofy'),
    progress: {
        color: '#18181b',
    },
});
