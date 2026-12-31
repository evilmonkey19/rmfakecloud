import {useEffect} from "react";
import { BrowserRouter as Router, Route, Switch, useLocation } from "react-router-dom";
import { ToastContainer } from 'react-toastify';

import apiService from "./services/api.service";
import { AuthProvider } from "./common/useAuthContext";
import Role from "./common/Role";
import { PrivateRoute } from "./components/PrivateRoute";
import AppShell from "./components/AppShell";
import PasscodeResets, { PasscodeResetsProvider } from "./components/PasscodeResets";

import Login from "./pages/Login";
import Connect from "./pages/Connect";
import Documents from "./pages/Documents";
import Integrations from "./pages/Integrations";
import Profile from "./pages/Profile";
import Admin from "./pages/Admin";
import ScreenShare from "./pages/ScreenShare";
import NoMatch from "./pages/404";
import {
  EntryPlaceholder,
  FilterPlaceholder,
  SearchPlaceholder,
  TagsPlaceholder,
  TrashPlaceholder,
} from "./pages/Placeholder";
import DevPage from "./pages/DevPage";

import "react-toastify/dist/ReactToastify.css";

import "./App.scss"

import { pdfjs } from "react-pdf";
pdfjs.GlobalWorkerOptions.workerSrc = "/pdf.worker.min.mjs";

function AppContent() {
  const location = useLocation();
  const isDevPage = location.pathname.startsWith("/dev/page/");
  if (isDevPage) {
    return (
      <div style={{minHeight: "100vh", background: "#fff"}}>
        <Switch>
          <PrivateRoute exact path="/dev/page/:docid/:n" component={DevPage} />
          <Route component={NoMatch} />
        </Switch>
      </div>
    );
  }
  return (
    <Switch>
      <Route path="/login" component={Login} />
      <PrivateRoute path="/connect" component={Connect} />
      <PrivateRoute path="/pair" component={Connect} />
      <PrivateRoute path="/" component={ShellRoutes} />
      <Route component={NoMatch} />
    </Switch>
  );
}

function DocumentsHost({ title }) {
  return (
    <div className="rm-documents-host">
      {title && <h1 className="rm-page-title">{title}</h1>}
      <div className="rm-documents-frame">
        <Documents />
      </div>
    </div>
  );
}

function ShellRoutes() {
  return (
    <PasscodeResetsProvider>
      <AppShell>
        <PasscodeResets />
        <Switch>
          <Route exact path="/" render={() => <DocumentsHost title="My files" />} />
          <Route
            path="/documents/:itemId?"
            render={() => <DocumentsHost title="Documents" />}
          />
          <Route path="/folder/:id" render={() => <EntryPlaceholder kind="folder" />} />
          <Route path="/filter/:filter" component={FilterPlaceholder} />
          <Route path="/tags" component={TagsPlaceholder} />
          <Route path="/trash" component={TrashPlaceholder} />
          <Route path="/search" component={SearchPlaceholder} />
          <Route path="/doc/:id" render={() => <EntryPlaceholder kind="doc" />} />
          <Route path="/integrations" component={Integrations} />
          <Route path="/profile" component={Profile} />
          <Route path="/screenshare" component={ScreenShare} />
          <PrivateRoute path="/admin" roles={[Role.Admin]} component={Admin} />
          <Route component={NoMatch} />
        </Switch>
      </AppShell>
    </PasscodeResetsProvider>
  );
}

export default function App() {

  useEffect(() => {
    apiService.checkLogin()
  }, [])

  return (
    <>
      <AuthProvider>
        <Router>
          <AppContent />
        </Router>
      </AuthProvider>
      <ToastContainer autoClose={2000} />
    </>
  );
}
