import {
  AlertTriangle,
  CheckCircle2,
  Download,
  FileCode2,
  Upload,
} from 'lucide-react';

import React, { useMemo, useRef, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { EggImportResponse } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import { Button } from '../ui/Button';
import { CopyButton } from '../ui/CopyButton';
import { Modal } from '../ui/Modal';

interface EggImporterModalProps {
  isOpen: boolean;
  onClose: () => void;
}

type FormatOption = 'auto' | 'json' | 'yaml';

export const EggImporterModal: React.FC<EggImporterModalProps> = ({
  isOpen,
  onClose,
}) => {
  const { t } = useTranslation();
  const [content, setContent] = useState('');
  const [format, setFormat] = useState<FormatOption>('auto');
  const [selectedFileName, setSelectedFileName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<EggImportResponse | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const formattedRecipeJson = useMemo(() => {
    if (!result) return '';
    try {
      return JSON.stringify(result.recipe, null, 2);
    } catch {
      return String(result.recipe ?? '');
    }
  }, [result]);

  const handleFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;

    setSelectedFileName(file.name);
    const lower = file.name.toLowerCase();
    if (lower.endsWith('.yaml') || lower.endsWith('.yml')) {
      setFormat('yaml');
    } else if (lower.endsWith('.json')) {
      setFormat('json');
    }

    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        setContent(reader.result);
        setError('');
        setResult(null);
      }
    };
    reader.readAsText(file);
  };

  const handleConvert = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = content.trim();
    if (!trimmed) {
      setError(t('eggImporter.emptyError'));
      return;
    }

    setBusy(true);
    setError('');
    try {
      const response = await api.importEgg({
        content: trimmed,
        ...(format !== 'auto' ? { format } : {}),
      });
      setResult(response.data);
    } catch (err) {
      setResult(null);
      setError(getApiErrorMessage(err, t('eggImporter.convertError')));
    } finally {
      setBusy(false);
    }
  };

  const handleDownload = () => {
    if (!formattedRecipeJson) return;
    const recipeObj =
      result?.recipe && typeof result.recipe === 'object'
        ? (result.recipe as { id?: unknown })
        : null;
    const baseName =
      recipeObj && typeof recipeObj.id === 'string' && recipeObj.id.trim()
        ? recipeObj.id.trim().replace(/[^a-zA-Z0-9._-]+/g, '-')
        : 'recipe-v2';

    const blob = new Blob([formattedRecipeJson], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${baseName}.json`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title={
        <span className="tw:inline-flex tw:items-center tw:gap-2">
          <FileCode2 size={20} className="tw:text-primary" />
          <span>{t('eggImporter.title')}</span>
        </span>
      }
      contentClassName="tw:max-w-[760px]!"
    >
      <div className="tw:flex tw:flex-col tw:gap-4">
        <p className="tw:m-0 tw:text-sm tw:text-text-muted">
          {t('eggImporter.description')}
        </p>

        <form onSubmit={handleConvert} className="tw:flex tw:flex-col tw:gap-4">
          <div className="tw:grid tw:grid-cols-1 tw:gap-3 tw:sm:grid-cols-2">
            <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
              <span>{t('eggImporter.formatLabel')}</span>
              <select
                aria-label={t('eggImporter.formatLabel')}
                value={format}
                onChange={(e) => setFormat(e.target.value as FormatOption)}
                className="tw:box-border tw:h-[38px] tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:focus:border-primary"
              >
                <option value="auto">{t('eggImporter.formatAuto')}</option>
                <option value="json">{t('eggImporter.formatJson')}</option>
                <option value="yaml">{t('eggImporter.formatYaml')}</option>
              </select>
            </label>

            <div className="tw:flex tw:flex-col tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
              <label htmlFor="egg-importer-file">
                {t('eggImporter.uploadLabel')}
              </label>
              <div className="tw:relative tw:flex tw:h-[38px] tw:items-center tw:justify-between tw:gap-2 tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-2.5">
                <input
                  id="egg-importer-file"
                  ref={fileInputRef}
                  type="file"
                  accept=".json,.yaml,.yml,application/json,text/yaml"
                  onChange={handleFileChange}
                  className="tw:sr-only"
                />
                <span className="tw:min-w-0 tw:flex-1 tw:truncate tw:text-xs tw:font-normal tw:text-text-muted">
                  {selectedFileName || t('eggImporter.chooseFilePlaceholder')}
                </span>
                <button
                  type="button"
                  onClick={() => fileInputRef.current?.click()}
                  className="tw:inline-flex tw:shrink-0 tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-md tw:border tw:border-primary/30 tw:bg-primary/15 tw:px-2.5 tw:py-1 tw:text-xs tw:font-semibold tw:text-primary tw:transition-colors tw:hover:bg-primary/25"
                >
                  <Upload size={13} />
                  <span>{t('eggImporter.chooseFileButton')}</span>
                </button>
              </div>
            </div>
          </div>

          <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
            <span>{t('eggImporter.contentLabel')}</span>
            <textarea
              aria-label={t('eggImporter.contentLabel')}
              rows={7}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              placeholder={t('eggImporter.contentPlaceholder')}
              className="tw:box-border tw:w-full tw:resize-y tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:p-3 tw:font-mono tw:text-xs tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary"
            />
          </label>

          {error && (
            <p
              role="alert"
              className="tw:m-0 tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {error}
            </p>
          )}

          <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
            <Button type="submit" disabled={busy}>
              <Upload size={16} />
              {busy
                ? t('eggImporter.converting')
                : t('eggImporter.convertButton')}
            </Button>
          </div>
        </form>

        {result && (
          <div className="tw:flex tw:flex-col tw:gap-4 tw:border-t tw:border-border tw:pt-4">
            {result.converted_fields.length > 0 && (
              <div>
                <h3 className="tw:mb-2 tw:mt-0 tw:flex tw:items-center tw:gap-1.5 tw:text-sm tw:font-semibold tw:text-text-main">
                  <CheckCircle2 size={16} className="tw:text-emerald-400" />
                  {t('eggImporter.convertedFields')}
                </h3>
                <div className="tw:flex tw:flex-wrap tw:gap-1.5">
                  {result.converted_fields.map((field) => (
                    <span
                      key={field}
                      className="tw:rounded-md tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-emerald-400"
                    >
                      {field}
                    </span>
                  ))}
                </div>
              </div>
            )}

            {result.warnings.length > 0 && (
              <div
                role="status"
                className="tw:rounded-lg tw:border tw:border-amber-500/35 tw:bg-amber-500/10 tw:p-3.5"
              >
                <h3 className="tw:mb-1.5 tw:mt-0 tw:flex tw:items-center tw:gap-1.5 tw:text-sm tw:font-semibold tw:text-amber-400">
                  <AlertTriangle size={16} />
                  {t('eggImporter.warnings')}
                </h3>
                <ul className="tw:m-0 tw:list-disc tw:space-y-1 tw:pl-5 tw:text-xs tw:text-text-main">
                  {result.warnings.map((warning, index) => (
                    <li key={`${index}-${warning}`}>{warning}</li>
                  ))}
                </ul>
              </div>
            )}

            <div>
              <div className="tw:mb-2 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
                <h3 className="tw:m-0 tw:text-sm tw:font-semibold tw:text-text-main">
                  {t('eggImporter.recipePreview')}
                </h3>
                <div className="tw:flex tw:items-center tw:gap-2">
                  <CopyButton
                    text={formattedRecipeJson}
                    className="tw:px-2.5 tw:py-1 tw:text-xs"
                  >
                    {t('eggImporter.copyJson')}
                  </CopyButton>
                  <Button
                    variant="secondary"
                    onClick={handleDownload}
                    className="tw:px-2.5 tw:py-1 tw:text-xs"
                  >
                    <Download size={14} />
                    {t('eggImporter.downloadJson')}
                  </Button>
                </div>
              </div>
              <pre className="tw:m-0 tw:max-h-[280px] tw:overflow-auto tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:p-3 tw:font-mono tw:text-xs tw:text-text-main">
                <code>{formattedRecipeJson}</code>
              </pre>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
};
