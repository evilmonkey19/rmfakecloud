import { useAuthState } from "../../common/useAuthContext";
import ResetPassword from "./ResetPassword";
import styles from "../Settings.module.scss";

const Profile = () => {
  const { state: { user } } = useAuthState();
  const userId = user.UserID || user.Email || "";
  const isSync15 = user.scopes === "sync15";

  return (
    <section className={styles.page}>
      <div className={styles.pageHeader}>
        <div>
          <h1 className={styles.title}>Profile</h1>
          <p className={styles.subtitle}>Account details and password for this reMarkable cloud account.</p>
        </div>
      </div>

      <div className={styles.section}>
        <h2 className={styles.sectionTitle}>Account</h2>
        <div className={styles.card}>
          <div className={styles.syncInfo}>
            <div>
              <div className={styles.infoItemLabel}>Username</div>
              <div className={styles.infoItemValue}>{userId}</div>
            </div>
            <div>
              <div className={styles.infoItemLabel}>Email</div>
              <div className={styles.infoItemValue}>{user.Email || userId}</div>
            </div>
            <div>
              <div className={styles.infoItemLabel}>Synchronization</div>
              <div className={styles.infoItemValue}>
                {isSync15 ? "Using sync 15" : "Standard sync"}
              </div>
            </div>
          </div>
        </div>
      </div>

      <ResetPassword />
    </section>
  );
};

export default Profile;
