import { useParams } from "react-router-dom";
import PageView from "../components/PageView";

export default function DevPage() {
  const { docid, n } = useParams();
  const page = Math.max(1, parseInt(n, 10) || 1);
  return (
    <div className="dev-page">
      <PageView doc={docid} page={page} width="100vw" />
    </div>
  );
}
