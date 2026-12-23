import { ScrollText } from 'lucide-react';

import React from 'react';

import { AuditLogsViewer } from '../components/audit/AuditLogsViewer';
import { useAuth } from '../context/AuthContext';

const AuditLogsPage: React.FC = () => {
  const { user } = useAuth();

  if (user?.role !== 'admin') {
    return (
      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-text-muted">
        Administrator access is required to view global audit logs.
      </div>
    );
  }

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div className="tw:flex tw:items-center tw:gap-3">
        <ScrollText size={26} className="tw:text-primary" />
        <h1 className="tw:m-0">Audit Logs</h1>
      </div>
      <AuditLogsViewer />
    </div>
  );
};

export default AuditLogsPage;
