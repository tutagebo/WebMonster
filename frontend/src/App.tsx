import { Link, Route, Routes } from "react-router-dom";
import { AppProvider } from "./app/AppContext";
import { AppLayout } from "./app/AppLayout";
import { AuthPage } from "./features/account/AuthPage";
import { MyPage } from "./features/account/MyPage";
import { HistoryPage } from "./features/history/HistoryPage";
import { HomePage } from "./features/home/HomePage";
import { LegalPage } from "./features/legal/LegalPage";
import { RoomForm } from "./features/rooms/RoomForm";
import { RoomPage } from "./features/rooms/RoomPage";

export function App() {
  return (
    <AppProvider>
      <AppLayout>
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/rooms/:roomId" element={<RoomPage />} />
          <Route path="/rooms/:roomId/history" element={<HistoryPage />} />
          <Route path="/rooms/:roomId/manage" element={<RoomForm manage />} />
          <Route path="/register" element={<AuthPage register />} />
          <Route path="/login" element={<AuthPage />} />
          <Route path="/me" element={<MyPage />} />
          <Route path="/rooms/new" element={<RoomForm />} />
          <Route path="/terms" element={<LegalPage />} />
          <Route path="/privacy" element={<LegalPage privacy />} />
          <Route
            path="*"
            element={
              <div className="page empty">
                <h1>道に迷ったみたい。</h1>
                <Link to="/">入口に戻る</Link>
              </div>
            }
          />
        </Routes>

      </AppLayout>
    </AppProvider>
  );
}
