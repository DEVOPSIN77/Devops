# Student Project Template — React + Express + PostgreSQL
echo "Creating project template..."

mkdir -p "$1"/{src,public}
cd "$1" || exit

# package.json
cat > package.json << 'PKG'
{
  "name": "student-project",
  "version": "1.0.0",
  "private": true,
  "scripts": {
    "start": "react-scripts start",
    "build": "react-scripts build",
    "server": "node server.js",
    "dev": "concurrently \"react-scripts start\" \"node server.js\""
  },
  "dependencies": {
    "react": "^18.3.1",
    "react-dom": "^18.3.1",
    "react-scripts": "5.0.1",
    "express": "^4.19.2",
    "pg": "^8.12.0",
    "concurrently": "^8.2.2"
  }
}
PKG

# Express server (API + static files)
cat > server.js << 'SRV'
const express = require('express');
const path = require('path');
const { Pool } = require('pg');

const app = express();
const PORT = process.env.PORT || 3000;
const DATABASE_URL = process.env.DATABASE_URL || 'postgres://student:student@localhost:5432/student_projects';
const SCHEMA = process.env.PG_SCHEMA || 'public';

app.use(express.json());

// PostgreSQL connection (shared DB, per-project schema)
const pool = new Pool({
  connectionString: DATABASE_URL,
  max: 5,
});

// Auto-create schema on startup
pool.query(`CREATE SCHEMA IF NOT EXISTS "${SCHEMA}"`)
  .then(() => {
    pool.query(`CREATE TABLE IF NOT EXISTS "${SCHEMA}".items (
      id SERIAL PRIMARY KEY,
      name VARCHAR(255) NOT NULL,
      created_at TIMESTAMPTZ DEFAULT NOW()
    )`);
  })
  .catch(err => console.error('Schema init error:', err.message));

// API example
app.get('/api/items', async (req, res) => {
  try {
    const result = await pool.query(`SELECT * FROM "${SCHEMA}".items ORDER BY created_at DESC`);
    res.json(result.rows);
  } catch (err) {
    res.status(500).json({ error: err.message });
  }
});

app.post('/api/items', async (req, res) => {
  try {
    const { name } = req.body;
    const result = await pool.query(
      `INSERT INTO "${SCHEMA}".items (name) VALUES ($1) RETURNING *`,
      [name]
    );
    res.status(201).json(result.rows[0]);
  } catch (err) {
    res.status(500).json({ error: err.message });
  }
});

// Health check
app.get('/api/health', (req, res) => {
  res.json({ status: 'ok', schema: SCHEMA, projectId: process.env.PROJECT_ID });
});

// Serve React static build in production
app.use(express.static(path.join(__dirname, 'build')));
app.get('*', (req, res) => {
  res.sendFile(path.join(__dirname, 'build', 'index.html'));
});

app.listen(PORT, () => {
  console.log(`Project running on port ${PORT}, schema: ${SCHEMA}`);
});
SRV

# React App
cat > src/index.js << 'REACT'
import React, { useState, useEffect } from 'react';
import ReactDOM from 'react-dom/client';

function App() {
  const [items, setItems] = useState([]);
  const [name, setName] = useState('');

  useEffect(() => {
    fetch('/api/items')
      .then(r => r.json())
      .then(setItems)
      .catch(console.error);
  }, []);

  const addItem = async (e) => {
    e.preventDefault();
    const res = await fetch('/api/items', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name }),
    });
    const item = await res.json();
    setItems([item, ...items]);
    setName('');
  };

  return (
    <div style={{ maxWidth: 600, margin: '40px auto', fontFamily: 'sans-serif' }}>
      <h1>🎓 Student Project</h1>
      <p>React + Express + PostgreSQL (Schema: {process.env.PG_SCHEMA || 'default'})</p>
      <form onSubmit={addItem} style={{ margin: '20px 0' }}>
        <input
          placeholder="Enter item name"
          value={name}
          onChange={e => setName(e.target.value)}
          style={{ padding: 8, marginRight: 8 }}
        />
        <button type="submit" style={{ padding: '8px 16px' }}>Add</button>
      </form>
      <ul>
        {items.map(item => (
          <li key={item.id}>{item.name} — {new Date(item.created_at).toLocaleString()}</li>
        ))}
      </ul>
    </div>
  );
}

const root = ReactDOM.createRoot(document.getElementById('root'));
root.render(<App />);
REACT

cat > public/index.html << 'HTML'
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Student Project</title>
</head>
<body>
  <div id="root"></div>
</body>
</html>
HTML

echo "✅ Project template created at: $1"
echo ""
echo "Next steps:"
echo "  cd $1"
echo "  npm install"
echo "  npm run dev"
